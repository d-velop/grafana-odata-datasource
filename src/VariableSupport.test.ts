import { DataFrame, DataQueryRequest, FieldType, toDataFrame } from '@grafana/data';
import { lastValueFrom, of } from 'rxjs';
import { ODataSource } from './DataSource';
import { ODataQuery, Property } from './types';
import { ODataVariableSupport } from './VariableSupport';

const id: Property = { name: 'id', type: 'Edm.Int32' };
const name: Property = { name: 'name', type: 'Edm.String' };
const day: Property = { name: 'day', type: 'Edm.Date' };
const changedAt: Property = { name: 'changedAt', type: 'Edm.DateTimeOffset' };

const frame = toDataFrame({
  fields: [
    { name: 'changedAt', type: FieldType.time, values: [1650544250500, null, 1650544250500] },
    { name: 'id', type: FieldType.number, values: [1, 2, null] },
    { name: 'name', type: FieldType.string, values: ['Kitchen', null, 'Nowhere'] },
    { name: 'day', type: FieldType.time, values: [1650499200000, 1650585600000, null] },
  ],
});

async function optionsFor(properties: Property[] | undefined, refId = 'A') {
  const query = jest.fn().mockReturnValue(of({ data: [frame] }));
  const support = new ODataVariableSupport({ query } as unknown as ODataSource);
  const request = { targets: [{ refId, properties }] } as DataQueryRequest<ODataQuery>;
  const { data } = await lastValueFrom(support.query(request));
  const options = (data as DataFrame[]).map(({ fields, length }) => {
    const rows = Array.from({ length }, (_, row) => fields.map((field) => [field.name, field.values[row]]));
    return rows.map((row) => Object.fromEntries(row));
  });
  return { options, request: query.mock.calls[0][0] as DataQueryRequest<ODataQuery> };
}

describe('ODataVariableSupport', () => {
  it('uses the value as text without a text property and skips entities without value', async () => {
    const { options } = await optionsFor([id]);

    expect(options).toEqual([[{ text: '1', value: '1' }, { text: '2', value: '2' }]]);
  });

  it('shows the text property and falls back to the value if it is missing', async () => {
    const { options } = await optionsFor([id, name]);

    expect(options).toEqual([[{ text: 'Kitchen', value: '1' }, { text: '2', value: '2' }]]);
  });

  it.each([
    [day, ['2022-04-21', '2022-04-22']],
    [changedAt, ['2022-04-21T12:30:50.500Z', '2022-04-21T12:30:50.500Z']],
  ])('formats times so that they can be used in filters: %j', async (property, expected) => {
    const { options } = await optionsFor([property]);

    expect(options[0].map(({ value }) => value)).toEqual(expected);
  });

  it('has no values for a property which is missing in the response', async () => {
    const { options } = await optionsFor([{ name: 'removed', type: 'Edm.String' }]);

    expect(options).toEqual([[]]);
  });

  it.each([[undefined], [[]]])('has no values without a value property: %j', async (properties) => {
    const { options } = await optionsFor(properties);

    expect(options).toEqual([]);
  });

  it.each([
    ['', 'Variable'],
    ['B', 'B'],
  ])('queries the data source with a refId, given: "%s"', async (refId, expected) => {
    const { request } = await optionsFor([id], refId);

    expect(request.targets).toEqual([{ refId: expected, properties: [id] }]);
  });
});
