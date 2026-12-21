import { DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { ODataSource } from './DataSource';
import { FilterCondition, ODataOptions, ODataQuery } from './types';

type Format = (value: unknown, variable: { name: string }) => string;

const selected: Record<string, unknown> = {};
const options: Record<string, string[]> = { room: ['Room 1', "Children's room"], level: ['error', 'info'] };

function currentValue(name: string, scopedVars?: ScopedVars) {
  const value = scopedVars?.[name]?.value ?? selected[name];
  return Array.isArray(value) && value.includes('$__all') ? options[name] : value;
}

const replace = (text: string, scopedVars?: ScopedVars, format?: Format) =>
  text.replace(/\$(\w+)/g, (_, name) => format!(currentValue(name, scopedVars), { name }));

const getVariables = () => [
  { type: 'adhoc', name: 'filters' },
  ...Object.entries(selected).map(([name, value]) => ({ type: 'query', name, current: { value } })),
];

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({ replace, getVariables }),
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
  beforeEach(() => {
    selected.room = 'Room 1';
  });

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

  const filterBy = (...conditions: Array<Partial<FilterCondition>>): ODataQuery => ({
    ...aQuery(),
    filterConditions: conditions.map((condition) => ({
      property: { name: 'room', type: 'Edm.String' },
      operator: 'eq',
      value: '$room',
      ...condition,
    })),
  });
  const filtersFor = (query: ODataQuery, scopedVars: ScopedVars = {}) =>
    dataSource.applyTemplateVariables(query, scopedVars).filterConditions;

  it('passes several selected values and doubles their apostrophes', () => {
    selected.room = ['Room 1', "Children's room"];

    expect(filtersFor(filterBy({}))).toEqual([
      { ...filterBy({}).filterConditions![0], value: 'Room 1', values: ['Room 1', "Children''s room"] },
    ]);
  });

  it('passes a single value of a multi-value variable as a single value', () => {
    selected.room = ["Children's room"];

    expect(filtersFor(filterBy({}))).toEqual([{ ...filterBy({}).filterConditions![0], value: "Children''s room" }]);
  });

  it('passes several selected numbers', () => {
    selected.room = [1, 2];
    const sensor = { property: { name: 'sensorId', type: 'Edm.Int32' } };

    expect(filtersFor(filterBy(sensor))?.[0].values).toEqual(['1', '2']);
  });

  it('combines the values of several variables with the text around them', () => {
    selected.room = ['A', 'B'];
    selected.level = ['error', 'info'];

    expect(filtersFor(filterBy({ value: '$room: $level!' }))?.[0].values).toEqual([
      'A: error!',
      'A: info!',
      'B: error!',
      'B: info!',
    ]);
  });

  it('passes an empty value without any selection', () => {
    selected.room = [];

    expect(filtersFor(filterBy({}))).toEqual([{ ...filterBy({}).filterConditions![0], value: '' }]);
  });

  it.each([[['$__all']], ['$__all']])('drops only the condition of a variable set to All: %j', (all) => {
    selected.room = all;
    options['$__all'] = options.room;
    const other = { property: { name: 'level', type: 'Edm.String' }, operator: 'ne', value: 'info' };

    expect(filtersFor(filterBy({}, other), all === '$__all' ? { room: { value: options.room } } : {})).toEqual([other]);
  });

  it('keeps the condition of a panel which is repeated for each value of All', () => {
    selected.room = ['$__all'];

    expect(filtersFor(filterBy({}), { room: { text: 'Room 1', value: 'Room 1' } })?.[0].value).toBe('Room 1');
  });
});
