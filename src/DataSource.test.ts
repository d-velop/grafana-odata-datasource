import { DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { ODataSource, escapeTextVariable } from './DataSource';
import { ODataOptions, ODataQuery } from './types';

const replace = jest.fn((value: string, scopedVars?: ScopedVars, format?: (value: unknown) => string) => {
  const room = scopedVars?.room?.value ?? 'Room 1';
  return value.replace('$room', format ? format(room) : String(room));
});

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({ replace }),
}));

const aQuery = (): ODataQuery => ({
  refId: 'A',
  entitySet: { name: 'Temperatures', entityType: 'Test.Temperatures' },
  timeProperty: { name: 'time', type: 'Edm.DateTimeOffset' },
  properties: [{ name: 'value1', type: 'Edm.Double' }],
  filterConditions: [
    { property: { name: 'room', type: 'Edm.String' }, operator: 'eq', value: '$room' },
    { property: { name: 'value1', type: 'Edm.Double' }, operator: 'gt', value: '5' },
  ],
});

describe('applyTemplateVariables', () => {
  const dataSource = new ODataSource({} as DataSourceInstanceSettings<ODataOptions>);

  it('replaces variables in filter values and keeps everything else', () => {
    const result = dataSource.applyTemplateVariables(aQuery(), { room: { text: 'Room 42', value: 'Room 42' } });

    const [roomCondition, otherCondition] = aQuery().filterConditions!;
    expect(result).toEqual({
      ...aQuery(),
      filterConditions: [{ ...roomCondition, value: 'Room 42' }, otherCondition],
    });
  });

  it('leaves the original query unchanged', () => {
    const query = aQuery();

    dataSource.applyTemplateVariables(query, { room: { text: 'Room 42', value: 'Room 42' } });

    expect(query).toEqual(aQuery());
  });

  it('accepts queries without filter conditions', () => {
    const { filterConditions, ...queryWithoutFilter } = aQuery();

    expect(dataSource.applyTemplateVariables(queryWithoutFilter, {})).toEqual(queryWithoutFilter);
  });

  it('doubles apostrophes in variable values of text properties', () => {
    const result = dataSource.applyTemplateVariables(aQuery(), {
      room: { text: "Rock 'n' Roll", value: "Rock 'n' Roll" },
    });

    expect(result.filterConditions?.[0].value).toBe("Rock ''n'' Roll");
  });

  it('keeps apostrophes in variable values of other properties', () => {
    const query: ODataQuery = {
      ...aQuery(),
      filterConditions: [{ property: { name: 'time', type: 'Edm.DateTime' }, operator: 'ge', value: '$room' }],
    };
    const literal = "datetime'2022-04-21T00:00:00'";

    const result = dataSource.applyTemplateVariables(query, { room: { text: literal, value: literal } });

    expect(result.filterConditions?.[0].value).toBe(literal);
  });
});

describe('escapeTextVariable', () => {
  it('doubles apostrophes in a single value', () => {
    expect(escapeTextVariable("B's Beverages")).toBe("B''s Beverages");
  });

  it('keeps the format of multiple values', () => {
    expect(escapeTextVariable(["B's", 'C'])).toBe("{B''s,C}");
  });

  it('formats one of multiple values as the value', () => {
    expect(escapeTextVariable(["B's"])).toBe("B''s");
  });
});
