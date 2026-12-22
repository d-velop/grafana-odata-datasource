import {
  AdHocVariableFilter,
  DataQueryRequest,
  DataSourceInstanceSettings,
  dateTime,
  FieldType,
  ScopedVars,
  toDataFrame,
} from '@grafana/data';
import { DataSourceWithBackend } from '@grafana/runtime';
import { lastValueFrom, of, throwError } from 'rxjs';
import { ODataSource } from './DataSource';
import { FilterCondition, Metadata, ODataOptions, ODataQuery } from './types';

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

describe('row limit', () => {
  it.each([
    ['the row limit of the data source', { jsonData: { rowLimit: 500 } }, 500],
    ['the default without a row limit', { jsonData: {} }, 10000],
    ['the default without settings', {}, 10000],
  ])('is %s', (_, instanceSettings, expected) => {
    const dataSource = new ODataSource(instanceSettings as DataSourceInstanceSettings<ODataOptions>);

    expect(dataSource.rowLimit).toBe(expected);
  });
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

const metadata: Metadata = {
  entitySets: {
    Temperatures: { name: 'Temperatures', entityType: 'Test.Temperatures' },
    DeviceEvents: { name: 'DeviceEvents', entityType: 'Test.DeviceEvents' },
    Rooms: { name: 'Rooms', entityType: 'Test.Rooms' },
    Orphans: { name: 'Orphans', entityType: 'Test.Missing' },
  },
  entityTypes: {
    'Test.Temperatures': {
      name: 'Temperatures',
      qualifiedName: 'Test.Temperatures',
      properties: [
        { name: 'time', type: 'Edm.DateTimeOffset' },
        { name: 'room', type: 'Edm.String' },
        { name: 'sensorId', type: 'Edm.Int32' },
      ],
    },
    'Test.DeviceEvents': {
      name: 'DeviceEvents',
      qualifiedName: 'Test.DeviceEvents',
      properties: [
        { name: 'time', type: 'Edm.DateTimeOffset' },
        { name: 'room', type: 'Edm.String' },
        { name: 'level', type: 'Edm.String' },
      ],
    },
    'Test.Rooms': { name: 'Rooms', qualifiedName: 'Test.Rooms', properties: [{ name: 'name', type: 'Edm.String' }] },
  },
};

const queryOn = (name: string): ODataQuery => ({ refId: name, entitySet: metadata.entitySets[name] });

function aDataSource(getResource: jest.Mock = jest.fn().mockResolvedValue(metadata)) {
  const dataSource = new ODataSource({} as DataSourceInstanceSettings<ODataOptions>);
  dataSource.getResource = getResource;
  return dataSource;
}

describe('ad hoc filter keys', () => {
  it('offers the properties of the entity sets in the queries once, sorted', async () => {
    const result = await aDataSource().getTagKeys({
      filters: [],
      queries: [queryOn('Temperatures'), queryOn('DeviceEvents')],
    });

    expect(result).toEqual({ data: ['level', 'room', 'sensorId', 'time'].map((text) => ({ text })) });
  });

  it.each([
    ['no options', undefined],
    ['no queries', { filters: [] }],
    ['only unknown entity sets', { filters: [], queries: [{ refId: 'A' }, queryOn('Unknown')] }],
  ])('offers the properties of all entity sets with %s', async (_, options) => {
    const result = await aDataSource().getTagKeys(options);

    expect(result.data.map(({ text }) => text)).toEqual(['level', 'name', 'room', 'sensorId', 'time']);
  });

  it('loads the metadata only once', async () => {
    const getResource = jest.fn().mockResolvedValue(metadata);
    const dataSource = aDataSource(getResource);

    await dataSource.getTagKeys();
    await dataSource.getTagKeys();

    expect(getResource).toHaveBeenCalledTimes(1);
    expect(getResource).toHaveBeenCalledWith('metadata', undefined, { showErrorAlert: false });
  });

  it.each([
    ['the message of the service', { status: 500, data: { message: 'Service unavailable' } }, 'Service unavailable'],
    ['the message of an error', new Error('Network error'), 'Network error'],
    ['a hint without message', undefined, 'The reason is unknown, see the Grafana log'],
  ])('reports %s if the metadata cannot be loaded and tries again later', async (_, error, message) => {
    const getResource = jest.fn().mockRejectedValueOnce(error).mockResolvedValue(metadata);
    const dataSource = aDataSource(getResource);

    const failed = await dataSource.getTagKeys();
    const retried = await dataSource.getTagKeys();

    expect(failed).toEqual({ data: [], error: { message } });
    expect(retried.data).toHaveLength(5);
  });
});

describe('ad hoc filter values', () => {
  const timeRange = { from: dateTime(0), to: dateTime(1000), raw: { from: 'now-1h', to: 'now' } };
  const levels = toDataFrame({
    fields: [{ name: 'level', type: FieldType.string, values: ['warning', null, 'error', 'warning'] }],
  });
  let backendQuery: jest.SpyInstance;

  beforeEach(() => {
    backendQuery = jest.spyOn(DataSourceWithBackend.prototype, 'query').mockReturnValue(of({ data: [levels] }));
  });

  afterEach(() => {
    backendQuery.mockRestore();
  });

  const valuesOf = (key: string, queries = [queryOn('Temperatures'), queryOn('DeviceEvents')]) =>
    aDataSource().getTagValues({ key, filters: [], queries, timeRange });

  it('reads the values from the first entity set with the property, once and sorted', async () => {
    const result = await valuesOf('level');

    expect(result).toEqual({ data: [{ text: 'error' }, { text: 'warning' }] });
    const request = backendQuery.mock.calls[0][0] as DataQueryRequest<ODataQuery>;
    expect(request.targets).toEqual([
      {
        refId: 'AdHocValues',
        entitySet: metadata.entitySets.DeviceEvents,
        properties: [{ name: 'level', type: 'Edm.String' }],
      },
    ]);
    expect(request.range).toBe(timeRange);
  });

  it('prefers the entity set of the first query', async () => {
    await valuesOf('room', [queryOn('DeviceEvents'), queryOn('Temperatures')]);

    const request = backendQuery.mock.calls[0][0] as DataQueryRequest<ODataQuery>;
    expect(request.targets[0].entitySet).toBe(metadata.entitySets.DeviceEvents);
  });

  it('sorts numbers by value and uses the current time range without one', async () => {
    const sensors = toDataFrame({ fields: [{ name: 'sensorId', type: FieldType.number, values: [10, 9, 10] }] });
    backendQuery.mockReturnValue(of({ data: [sensors] }));

    const result = await aDataSource().getTagValues({ key: 'sensorId', filters: [] });

    expect(result.data).toEqual([{ text: '9' }, { text: '10' }]);
    expect((backendQuery.mock.calls[0][0] as DataQueryRequest<ODataQuery>).range).toBeDefined();
  });

  it('offers nothing for an unknown property', async () => {
    const result = await valuesOf('unknown');

    expect(result).toEqual({ data: [] });
    expect(backendQuery).not.toHaveBeenCalled();
  });

  it('reports errors of the query', async () => {
    backendQuery.mockReturnValue(of({ data: [], errors: [{ message: 'Bad request' }] }));

    expect(await valuesOf('level')).toEqual({ data: [], error: { message: 'Bad request' } });
  });

  it('reports a failed query', async () => {
    backendQuery.mockReturnValue(throwError(() => new Error('Timeout')));

    expect(await valuesOf('level')).toEqual({ data: [], error: { message: 'Timeout' } });
  });

  it('reports metadata which cannot be loaded', async () => {
    const dataSource = aDataSource(jest.fn().mockRejectedValue(new Error('Offline')));

    expect(await dataSource.getTagValues({ key: 'level', filters: [] })).toEqual({
      data: [],
      error: { message: 'Offline' },
    });
  });
});

describe('ad hoc filters in queries', () => {
  let backendQuery: jest.SpyInstance;

  beforeEach(() => {
    selected.room = 'Room 1';
    backendQuery = jest.spyOn(DataSourceWithBackend.prototype, 'query').mockReturnValue(of({ data: [] }));
  });

  afterEach(() => {
    backendQuery.mockRestore();
  });

  const request = (filters?: AdHocVariableFilter[]) =>
    ({ targets: [aQuery()], filters }) as unknown as DataQueryRequest<ODataQuery>;

  async function loadedDataSource() {
    const dataSource = aDataSource();
    await lastValueFrom(dataSource.query(request([{ key: 'room', operator: '=', value: 'x' }])));
    backendQuery.mockClear();
    return dataSource;
  }

  const conditionsFor = async (...filters: AdHocVariableFilter[]) =>
    (await loadedDataSource()).applyTemplateVariables(aQuery(), {}, filters).filterConditions?.slice(2);

  it('runs queries without filters right away', async () => {
    const getResource = jest.fn();

    await lastValueFrom(aDataSource(getResource).query(request([])));
    await lastValueFrom(aDataSource(getResource).query(request()));

    expect(getResource).not.toHaveBeenCalled();
    expect(backendQuery).toHaveBeenCalledTimes(2);
  });

  it('loads the metadata before queries with filters', async () => {
    const getResource = jest.fn().mockResolvedValue(metadata);

    await lastValueFrom(aDataSource(getResource).query(request([{ key: 'room', operator: '=', value: 'x' }])));

    expect(getResource).toHaveBeenCalledTimes(1);
    expect(getResource.mock.invocationCallOrder[0]).toBeLessThan(backendQuery.mock.invocationCallOrder[0]);
  });

  it('fails queries with filters if the metadata cannot be loaded', async () => {
    const dataSource = aDataSource(jest.fn().mockRejectedValue(new Error('Offline')));

    await expect(
      lastValueFrom(dataSource.query(request([{ key: 'room', operator: '=', value: 'x' }])))
    ).rejects.toThrow('Offline');
    expect(backendQuery).not.toHaveBeenCalled();
  });

  it('ignores filters as long as the metadata is not loaded', () => {
    const result = aDataSource().applyTemplateVariables(aQuery(), {}, [{ key: 'room', operator: '=', value: 'x' }]);

    expect(result.filterConditions).toHaveLength(2);
  });

  it.each([
    ['=', 'eq'],
    ['!=', 'ne'],
    ['<', 'lt'],
    ['<=', 'le'],
    ['>', 'gt'],
    ['>=', 'ge'],
    ['=~', 'matchesPattern'],
    ['!~', 'notMatchesPattern'],
  ])('appends a filter with %s as %s', async (operator, expected) => {
    const result = await conditionsFor({ key: 'sensorId', operator, value: '7' });

    expect(result).toEqual([{ property: { name: 'sensorId', type: 'Edm.Int32' }, operator: expected, value: '7' }]);
  });

  it('keeps the conditions of the query in front', async () => {
    const dataSource = await loadedDataSource();

    const result = dataSource.applyTemplateVariables(aQuery(), {}, [{ key: 'room', operator: '=', value: 'Hall' }]);

    expect(result.filterConditions).toEqual([
      { ...aQuery().filterConditions![0], value: 'Room 1' },
      aQuery().filterConditions![1],
      { property: { name: 'room', type: 'Edm.String' }, operator: 'eq', value: 'Hall' },
    ]);
  });

  it('adds filters to queries without conditions', async () => {
    const { filterConditions, ...query } = aQuery();
    const dataSource = await loadedDataSource();

    const result = dataSource.applyTemplateVariables(query, {}, [{ key: 'room', operator: '!=', value: 'Hall' }]);

    expect(result.filterConditions).toEqual([
      { property: { name: 'room', type: 'Edm.String' }, operator: 'ne', value: 'Hall' },
    ]);
  });

  it.each([
    ['=|', 'eq'],
    ['!=|', 'ne'],
  ])('passes the values of %s as %s and doubles apostrophes in text', async (operator, expected) => {
    const result = await conditionsFor({ key: 'room', operator, value: 'Hall', values: ['Hall', "Children's room"] });

    expect(result).toEqual([
      {
        property: { name: 'room', type: 'Edm.String' },
        operator: expected,
        value: 'Hall',
        values: ['Hall', "Children''s room"],
      },
    ]);
  });

  it.each([
    ['a single value', { values: ["Children's room"] }],
    ['no list of values', {}],
  ])('passes one of with %s as a single value', async (_, values) => {
    const result = await conditionsFor({ key: 'room', operator: '=|', value: "Children's room", ...values });

    expect(result).toEqual([
      { property: { name: 'room', type: 'Edm.String' }, operator: 'eq', value: "Children''s room" },
    ]);
  });

  it('ignores a list of values for other operators', async () => {
    const result = await conditionsFor({ key: 'room', operator: '=', value: 'Hall', values: ['Hall', 'Kitchen'] });

    expect(result).toEqual([{ property: { name: 'room', type: 'Edm.String' }, operator: 'eq', value: 'Hall' }]);
  });

  it('passes an empty value for one of without values', async () => {
    const result = await conditionsFor({ key: 'room', operator: '=|', value: '', values: [] });

    expect(result).toEqual([{ property: { name: 'room', type: 'Edm.String' }, operator: 'eq', value: '' }]);
  });

  it('doubles apostrophes in patterns for any property type', async () => {
    const result = await conditionsFor({ key: 'sensorId', operator: '!~', value: "1'2" });

    expect(result?.[0].value).toBe("1''2");
  });

  it('keeps apostrophes in values of other property types', async () => {
    const result = await conditionsFor({ key: 'sensorId', operator: '=', value: "1'2" });

    expect(result?.[0].value).toBe("1'2");
  });

  it.each([
    ['properties of other entity sets', { key: 'level', operator: '=', value: 'error' }],
    ['one of with All', { key: 'room', operator: '=|', value: '$__all', values: ['$__all'] }],
    ['the pattern for All', { key: 'room', operator: '=~', value: '.*' }],
  ])('drops filters on %s', async (_, filter) => {
    expect(await conditionsFor(filter)).toEqual([]);
  });

  it('keeps a negated pattern for All', async () => {
    expect(await conditionsFor({ key: 'room', operator: '!~', value: '.*' })).toHaveLength(1);
  });

  it('drops all filters for unknown entity sets', async () => {
    const dataSource = await loadedDataSource();

    const result = dataSource.applyTemplateVariables({ refId: 'A' }, {}, [{ key: 'room', operator: '=', value: 'x' }]);

    expect(result.filterConditions).toBeUndefined();
  });

  it('rejects operators OData does not know', async () => {
    await expect(conditionsFor({ key: 'room', operator: 'groupBy', value: 'x' })).rejects.toThrow(
      'The filter operator groupBy is not supported'
    );
  });
});
