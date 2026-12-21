import { DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';
import { FilterCondition, ODataOptions, ODataQuery } from './types';
import { ODataVariableSupport } from './VariableSupport';

const allValue = '$__all';

function escapeTextVariable(value: unknown): string {
  return String(value).replaceAll("'", "''");
}

export class ODataSource extends DataSourceWithBackend<ODataQuery, ODataOptions> {
  annotations = {};

  constructor(instanceSettings: DataSourceInstanceSettings<ODataOptions>) {
    super(instanceSettings);
    this.variables = new ODataVariableSupport(this);
  }

  applyTemplateVariables(query: ODataQuery, scopedVars: ScopedVars) {
    return {
      ...query,
      filterConditions: query.filterConditions?.flatMap((condition) => interpolate(condition, scopedVars)),
    };
  }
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
