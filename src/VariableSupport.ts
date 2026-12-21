import { CustomVariableSupport, DataFrame, DataQueryRequest, DataQueryResponse, Field, FieldType } from '@grafana/data';
import { map, Observable } from 'rxjs';
import { VariableQueryEditor } from './components/VariableQueryEditor';
import type { ODataSource } from './DataSource';
import { ODataOptions, ODataQuery, Property } from './types';

export class ODataVariableSupport extends CustomVariableSupport<ODataSource, ODataQuery, ODataQuery, ODataOptions> {
  editor = VariableQueryEditor;

  constructor(private readonly dataSource: ODataSource) {
    super();
  }

  query(request: DataQueryRequest<ODataQuery>): Observable<DataQueryResponse> {
    const targets = request.targets.map((target) => ({ ...target, refId: target.refId || 'Variable' }));
    const [valueProperty, textProperty = valueProperty] = targets[0]?.properties ?? [];
    return this.dataSource.query({ ...request, targets }).pipe(
      map((response) => ({
        ...response,
        data: valueProperty ? response.data.map((frame) => optionsFrame(frame, valueProperty, textProperty)) : [],
      }))
    );
  }
}

function optionsFrame(frame: DataFrame, valueProperty: Property, textProperty: Property): DataFrame {
  const values = textsOf(frame, valueProperty);
  const texts = textsOf(frame, textProperty);
  const rows = values.flatMap((value, row) => (value === undefined ? [] : [{ value, text: texts[row] ?? value }]));
  return {
    ...frame,
    fields: [textField('text', rows.map(({ text }) => text)), textField('value', rows.map(({ value }) => value))],
    length: rows.length,
  };
}

export function textsOf(frame: DataFrame, property: Property): Array<string | undefined> {
  const field = frame.fields.find(({ name }) => name === property.name);
  return (field?.values ?? []).map((value) => {
    if (value === null || value === undefined) {
      return undefined;
    }
    if (field?.type !== FieldType.time) {
      return String(value);
    }
    const time = new Date(value).toISOString();
    return property.type === 'Edm.Date' ? time.slice(0, 10) : time;
  });
}

function textField(name: string, values: string[]): Field<string> {
  return { name, type: FieldType.string, config: {}, values };
}
