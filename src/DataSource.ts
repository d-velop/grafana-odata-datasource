import { DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';
import { FilterCondition, ODataOptions, ODataQuery } from './types';

export function escapeTextVariable(value: unknown): string {
  const text = Array.isArray(value) && value.length > 1 ? `{${value.join(',')}}` : String(value);
  return text.replaceAll("'", "''");
}

export class ODataSource extends DataSourceWithBackend<ODataQuery, ODataOptions> {
  annotations = {};

  constructor(instanceSettings: DataSourceInstanceSettings<ODataOptions>) {
    super(instanceSettings);
  }

  applyTemplateVariables(query: ODataQuery, scopedVars: ScopedVars) {
    const templateSrv = getTemplateSrv();
    const format = (filterCondition: FilterCondition) =>
      filterCondition.property.type === 'Edm.String' ? escapeTextVariable : undefined;

    return {
      ...query,
      filterConditions: query.filterConditions?.map((filterCondition) => ({
        ...filterCondition,
        value: templateSrv.replace(filterCondition.value, scopedVars, format(filterCondition)),
      })),
    };
  }
}
