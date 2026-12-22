import {
  AdHocVariableFilter,
  CoreApp,
  DataFrame,
  DataQueryRequest,
  DataQueryResponse,
  DataSourceGetTagKeysOptions,
  DataSourceGetTagValuesOptions,
  DataSourceInstanceSettings,
  getDefaultTimeRange,
  GetTagResponse,
  ScopedVars,
} from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv, isFetchError } from '@grafana/runtime';
import { from, lastValueFrom, mergeMap, Observable } from 'rxjs';
import { defaultRowLimit, EntitySet, FilterCondition, Metadata, ODataOptions, ODataQuery, Property } from './types';
import { ODataVariableSupport, textsOf } from './VariableSupport';

const allValue = '$__all';
const matchAllPattern = '.*';
const multiValueOperators = new Set(['=|', '!=|']);
const patternOperators = new Set(['=~', '!~']);
const adHocOperators: Record<string, string> = {
  '=': 'eq',
  '!=': 'ne',
  '<': 'lt',
  '<=': 'le',
  '>': 'gt',
  '>=': 'ge',
  '=|': 'eq',
  '!=|': 'ne',
  '=~': 'matchesPattern',
  '!~': 'notMatchesPattern',
};

function escapeTextVariable(value: unknown): string {
  return String(value).replaceAll("'", "''");
}

export class ODataSource extends DataSourceWithBackend<ODataQuery, ODataOptions> {
  annotations = {};
  private metadataRequest?: Promise<Metadata>;
  private metadata?: Metadata;
  readonly rowLimit: number;

  constructor(instanceSettings: DataSourceInstanceSettings<ODataOptions>) {
    super(instanceSettings);
    this.rowLimit = instanceSettings.jsonData?.rowLimit ?? defaultRowLimit;
    this.variables = new ODataVariableSupport(this);
  }

  query(request: DataQueryRequest<ODataQuery>): Observable<DataQueryResponse> {
    if (!request.filters?.length) {
      return super.query(request);
    }
    return from(this.getMetadata()).pipe(mergeMap(() => super.query(request)));
  }

  applyTemplateVariables(query: ODataQuery, scopedVars: ScopedVars, filters: AdHocVariableFilter[] = []) {
    const filterConditions = query.filterConditions?.flatMap((condition) => interpolate(condition, scopedVars));
    const properties = this.metadata ? propertiesOf(this.metadata, query.entitySet?.name) : [];
    const adHocConditions = filters.flatMap((filter) => adHocCondition(filter, properties));
    return {
      ...query,
      filterConditions: adHocConditions.length ? [...(filterConditions ?? []), ...adHocConditions] : filterConditions,
    };
  }

  async getTagKeys(options?: DataSourceGetTagKeysOptions<ODataQuery>): Promise<GetTagResponse> {
    try {
      const metadata = await this.getMetadata();
      const names = entitySetsOf(metadata, options?.queries).flatMap((entitySet) =>
        propertiesOf(metadata, entitySet.name).map(({ name }) => name)
      );
      return { data: [...new Set(names)].sort(byText).map((text) => ({ text })) };
    } catch (error) {
      return { data: [], error: { message: messageOf(error) } };
    }
  }

  async getTagValues(options: DataSourceGetTagValuesOptions<ODataQuery>): Promise<GetTagResponse> {
    try {
      const metadata = await this.getMetadata();
      const entitySet = entitySetsOf(metadata, options.queries).find((candidate) =>
        propertiesOf(metadata, candidate.name).some(({ name }) => name === options.key)
      );
      const property = entitySet && propertiesOf(metadata, entitySet.name).find(({ name }) => name === options.key);
      if (!entitySet || !property) {
        return { data: [] };
      }
      const response = await lastValueFrom(this.query(valuesRequest(entitySet, property, options)));
      if (response.errors?.length) {
        return { data: [], error: response.errors[0] };
      }
      const texts = (response.data as DataFrame[]).flatMap((frame) => textsOf(frame, property));
      const values = texts.filter((text): text is string => text !== undefined);
      return { data: [...new Set(values)].sort(byText).map((text) => ({ text })) };
    } catch (error) {
      return { data: [], error: { message: messageOf(error) } };
    }
  }

  private getMetadata(): Promise<Metadata> {
    this.metadataRequest ??= this.getResource<Metadata>('metadata', undefined, { showErrorAlert: false }).then(
      (metadata) => {
        this.metadata = metadata;
        return metadata;
      },
      (error: unknown) => {
        this.metadataRequest = undefined;
        throw error;
      }
    );
    return this.metadataRequest;
  }
}

function valuesRequest(
  entitySet: EntitySet,
  property: Property,
  options: DataSourceGetTagValuesOptions<ODataQuery>
): DataQueryRequest<ODataQuery> {
  return {
    requestId: 'AdHocValues',
    app: CoreApp.Dashboard,
    interval: '1s',
    intervalMs: 1000,
    range: options.timeRange ?? getDefaultTimeRange(),
    scopedVars: {},
    timezone: 'utc',
    startTime: Date.now(),
    targets: [{ refId: 'AdHocValues', entitySet, properties: [property] }],
  };
}

function entitySetsOf(metadata: Metadata, queries: ODataQuery[] = []): EntitySet[] {
  const used = queries.flatMap(({ entitySet }) => {
    const known = entitySet && metadata.entitySets[entitySet.name];
    return known ? [known] : [];
  });
  return used.length ? used : Object.values(metadata.entitySets);
}

function propertiesOf(metadata: Metadata, entitySetName: string | undefined): Property[] {
  const entitySet = entitySetName ? metadata.entitySets[entitySetName] : undefined;
  return (entitySet && metadata.entityTypes[entitySet.entityType]?.properties) || [];
}

function adHocCondition(filter: AdHocVariableFilter, properties: Property[]): FilterCondition[] {
  const property = properties.find(({ name }) => name === filter.key);
  const values = multiValueOperators.has(filter.operator) ? (filter.values ?? [filter.value]) : [filter.value];
  if (!property || values.includes(allValue) || (filter.operator === '=~' && filter.value === matchAllPattern)) {
    return [];
  }
  const operator = adHocOperators[filter.operator];
  if (!operator) {
    throw new Error(`The filter operator ${filter.operator} is not supported`);
  }
  const isText = property.type === 'Edm.String' || patternOperators.has(filter.operator);
  const formatted = values.map(isText ? escapeTextVariable : String);
  return [{ property, operator, value: formatted[0] ?? '', ...(formatted.length > 1 && { values: formatted }) }];
}

function messageOf(error: unknown): string {
  const { message } = ((isFetchError(error) ? error.data : error) ?? {}) as { message?: string };
  return message ?? 'The reason is unknown, see the Grafana log';
}

function byText(a: string, b: string): number {
  return a.localeCompare(b, undefined, { numeric: true });
}

function interpolate(condition: FilterCondition, scopedVars: ScopedVars): FilterCondition[] {
  const templateSrv = getTemplateSrv();
  const format = condition.property.type === 'Edm.String' ? escapeTextVariable : String;
  const selections: unknown[][] = [];
  let isAll = false;
  templateSrv.replace(condition.value, scopedVars, (value: unknown, variable: { name: string }) => {
    selections.push(Array.isArray(value) ? value : [value]);
    isAll ||= Array.isArray(value) && isAllSelected(variable.name);
    return '';
  });
  if (isAll) {
    return [];
  }
  const values = combine(selections).map((combination) => {
    const remaining = [...combination];
    return templateSrv.replace(condition.value, scopedVars, () => format(remaining.shift()));
  });
  return [{ ...condition, value: values[0] ?? '', ...(values.length > 1 && { values }) }];
}

function isAllSelected(name: string): boolean {
  const variable = getTemplateSrv()
    .getVariables()
    .find((candidate) => candidate.name === name);
  const selected = variable && 'current' in variable && 'value' in variable.current ? variable.current.value : undefined;
  return Array.isArray(selected) ? selected.includes(allValue) : selected === allValue;
}

function combine(selections: unknown[][]): unknown[][] {
  return selections.reduce<unknown[][]>(
    (combinations, selection) =>
      combinations.flatMap((combination) => selection.map((value) => [...combination, value])),
    [[]]
  );
}
