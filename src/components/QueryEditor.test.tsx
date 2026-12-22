import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { ODataSource } from '../DataSource';
import { Metadata, ODataQuery, Property, QueryFormat } from '../types';
import { QueryEditor } from './QueryEditor';
import { SeriesBySelect } from './SeriesBySelect';

jest.mock('./SeriesBySelect', () => ({
  SeriesBySelect: jest.fn(jest.requireActual('./SeriesBySelect').SeriesBySelect),
}));

const measuredAt: Property = { name: 'measuredAt', type: 'Edm.DateTimeOffset' };
const recordedOn: Property = { name: 'recordedOn', type: 'Edm.Date' };
const loggedAt: Property = { name: 'loggedAt', type: 'Edm.DateTime' };
const message: Property = { name: 'message', type: 'Edm.String' };
const severity: Property = { name: 'severity', type: 'Edm.String' };
const reading: Property = { name: 'reading', type: 'Edm.Double' };

const metadata: Metadata = {
  entityTypes: {
    'Test.Event': {
      name: 'Event',
      qualifiedName: 'Test.Event',
      properties: [measuredAt, recordedOn, loggedAt, message, severity, reading],
    },
    'Test.Room': { name: 'Room', qualifiedName: 'Test.Room', properties: [{ name: 'roomName', type: 'Edm.String' }] },
  },
  entitySets: {
    Events: { name: 'Events', entityType: 'Test.Event' },
    Rooms: { name: 'Rooms', entityType: 'Test.Room' },
  },
};

const events = metadata.entitySets.Events;
const readingAboveOne = { property: reading, operator: 'gt', value: '1' };

const completeLogsQuery: Partial<ODataQuery> = {
  timeProperty: measuredAt,
  properties: [reading],
  filterConditions: [readingAboveOne],
  format: QueryFormat.Logs,
  logLineProperty: message,
  logLevelProperty: severity,
};

async function renderEditor(
  query: Partial<ODataQuery>,
  getResource = jest.fn().mockResolvedValue(metadata),
  rowLimit = 10000
) {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const datasource = { getResource, rowLimit } as unknown as ODataSource;
  const fullQuery = { refId: 'A', entitySet: events, ...query };
  const { unmount } = render(
    <QueryEditor
      datasource={datasource}
      query={fullQuery}
      onChange={onChange}
      onRunQuery={onRunQuery}
    />
  );
  await act(async () => {});
  return { query: fullQuery, onChange, onRunQuery, unmount };
}

function openSelect(label: string) {
  const input = screen.getByLabelText(label);
  fireEvent.focus(input);
  fireEvent.keyDown(input, { key: 'ArrowDown', code: 'ArrowDown', keyCode: 40 });
}

function clear(label: string, key: string) {
  const input = screen.getByLabelText(label);
  fireEvent.focus(input);
  fireEvent.keyDown(input, { key });
}

async function openSeriesBy() {
  await act(async () => fireEvent.click(screen.getByLabelText('Series by')));
}

function optionLabels() {
  return screen.getAllByRole('option').map((option) => option.textContent);
}

function choose(label: string, option: string) {
  openSelect(label);
  fireEvent.click(screen.getByRole('option', { name: option }));
}

const seeLog = 'The reason is unknown, see the Grafana log';

describe('QueryEditor', () => {
  beforeAll(() => {
    const menuSize = { x: 0, y: 0, top: 0, left: 0, right: 400, bottom: 400, width: 400, height: 400 };
    jest
      .spyOn(Element.prototype, 'getBoundingClientRect')
      .mockReturnValue({ ...menuSize, toJSON: () => menuSize } as DOMRect);
    jest.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(menuSize.width);
    jest.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(menuSize.height);
  });

  afterAll(() => jest.restoreAllMocks());

  it('resets the selections of the previous entity set when the entity set changes', async () => {
    const { onChange } = await renderEditor({
      timeProperty: measuredAt,
      properties: [reading],
      format: QueryFormat.Logs,
      logLineProperty: message,
      logLevelProperty: severity,
      seriesProperties: [severity],
    });

    choose('Entity set', 'Rooms');

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        entitySet: metadata.entitySets.Rooms,
        timeProperty: null,
        properties: [],
        logLineProperty: null,
        logLevelProperty: null,
        seriesProperties: [],
      })
    );
  });

  it('shows value and text only for variables', async () => {
    await renderEditor({});

    expect(screen.queryByLabelText('Value')).toBeNull();
    expect(screen.queryByLabelText('Text')).toBeNull();
    expect(screen.getByRole('button', { name: '+ Select' })).toBeInTheDocument();
  });

  it('offers only date and time properties as time property', async () => {
    await renderEditor({});

    openSelect('Time property');

    expect(optionLabels()).toEqual(['(None)', 'measuredAt', 'recordedOn', 'loggedAt']);
  });

  it.each(['Log line', 'Log level'])('offers only text properties as %s', async (label) => {
    await renderEditor({ format: QueryFormat.Logs });

    openSelect(label);

    expect(optionLabels()).toEqual(['(None)', 'message', 'severity']);
  });

  it('takes the type of a filter property from the metadata', async () => {
    const { onChange } = await renderEditor({
      filterConditions: [{ property: { name: '', type: '' }, operator: 'ge', value: '2022-04-21' }],
    });

    choose('Filter property', 'loggedAt');

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        filterConditions: [{ property: loggedAt, operator: 'ge', value: '2022-04-21' }],
      })
    );
  });

  it('removes the chosen property', async () => {
    const { onChange } = await renderEditor({ properties: [reading, message, severity] });

    fireEvent.click(screen.getAllByRole('button', { name: '-' })[1]);

    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ properties: [reading, severity] }));
  });

  it('removes the chosen filter condition', async () => {
    const first = { property: reading, operator: 'gt', value: '1' };
    const second = { property: message, operator: 'eq', value: 'started' };
    const third = { property: severity, operator: 'eq', value: 'error' };
    const { onChange } = await renderEditor({ filterConditions: [first, second, third] });

    fireEvent.click(screen.getAllByRole('button', { name: '-' })[1]);

    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ filterConditions: [first, third] }));
  });

  it('switches the format', async () => {
    const { onChange, onRunQuery } = await renderEditor({});

    fireEvent.click(screen.getByRole('radio', { name: 'Count' }));

    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ format: QueryFormat.Count }));
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['Time property', 'recordedOn', { timeProperty: recordedOn }],
    ['Time property', '(None)', { timeProperty: undefined }],
    ['Log line', 'severity', { logLineProperty: severity }],
    ['Log level', 'message', { logLevelProperty: message }],
    ['Select property', 'message', { properties: [message] }],
    ['Filter operator', 'ne', { filterConditions: [{ ...readingAboveOne, operator: 'ne' }] }],
  ])('changes only the chosen setting and runs the query when %s is set to %s', async (label, option, expected) => {
    const { query, onChange, onRunQuery } = await renderEditor(completeLogsQuery);

    choose(label, option);

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith({ ...query, ...expected });
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['Entity set', 'Events'],
    ['Time property', 'measuredAt'],
    ['Log line', 'message'],
    ['Log level', 'severity'],
    ['Select property', 'reading'],
    ['Filter property', 'reading'],
    ['Filter operator', 'gt'],
  ])('does not run the query when %s is set to %s again', async (label, option) => {
    const { onChange, onRunQuery } = await renderEditor(completeLogsQuery);

    choose(label, option);

    expect(onChange).not.toHaveBeenCalled();
    expect(onRunQuery).not.toHaveBeenCalled();
  });

  it.each([
    [
      'Entity set',
      {
        entitySet: undefined,
        timeProperty: null,
        properties: [],
        logLineProperty: null,
        logLevelProperty: null,
        seriesProperties: [],
      },
    ],
    ['Time property', { timeProperty: undefined }],
    ['Log line', { logLineProperty: undefined }],
    ['Log level', { logLevelProperty: undefined }],
    ['Select property', { properties: [{ name: '', type: '' }] }],
    ['Filter property', { filterConditions: [{ ...readingAboveOne, property: { name: '', type: '' } }] }],
    ['Filter operator', { filterConditions: [{ ...readingAboveOne, operator: '' }] }],
  ])('clears %s with the keyboard and runs the query', async (label, expected) => {
    for (const key of ['Delete', 'Backspace']) {
      const { query, onChange, onRunQuery, unmount } = await renderEditor(completeLogsQuery);

      clear(label, key);

      expect(onChange).toHaveBeenCalledTimes(1);
      expect(onChange).toHaveBeenCalledWith({ ...query, ...expected });
      expect(onRunQuery).toHaveBeenCalledTimes(1);
      unmount();
    }
  });

  it.each([
    ['the first', undefined, []],
    ['another', [reading], [reading]],
  ])('adds %s property without running the query', async (_, properties, existing) => {
    const { onChange, onRunQuery } = await renderEditor({ properties });

    fireEvent.click(screen.getByRole('button', { name: '+ Select' }));

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({ properties: [...existing, { name: '', type: '' }] })
    );
    expect(onRunQuery).not.toHaveBeenCalled();
  });

  it.each([
    ['the first', undefined, []],
    ['another', [readingAboveOne], [readingAboveOne]],
  ])('adds %s filter condition without running the query', async (_, filterConditions, existing) => {
    const { onChange, onRunQuery } = await renderEditor({ filterConditions });

    fireEvent.click(screen.getByRole('button', { name: '+ Filter condition' }));

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        filterConditions: [...existing, { property: { name: '', type: '' }, operator: '', value: '' }],
      })
    );
    expect(onRunQuery).not.toHaveBeenCalled();
  });

  it('shows placeholders for a new filter condition', async () => {
    await renderEditor({ filterConditions: [{ property: { name: '', type: '' }, operator: '', value: '' }] });

    expect(screen.getByText('(Operator)')).toBeInTheDocument();
    expect(screen.getByLabelText('Filter value')).toHaveValue('');
  });

  it('runs the query only after the filter value is complete', async () => {
    const { onChange, onRunQuery } = await renderEditor({ filterConditions: [readingAboveOne] });
    const input = screen.getByLabelText('Filter value');

    fireEvent.change(input, { target: { value: '25' } });

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({ filterConditions: [{ ...readingAboveOne, value: '25' }] })
    );
    expect(onRunQuery).not.toHaveBeenCalled();

    fireEvent.blur(input);

    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['is not chosen yet', undefined],
    ['is missing in the metadata', { name: 'Removed', entityType: 'Test.Removed' }],
  ])('offers no properties if the entity set %s', async (_, entitySet) => {
    await renderEditor({ entitySet });

    openSelect('Time property');

    expect(screen.queryAllByRole('option')).toEqual([]);
  });

  it('offers every property except the time property for the series', async () => {
    await renderEditor({ timeProperty: measuredAt });

    await openSeriesBy();

    expect(optionLabels()).toEqual(['recordedOn', 'loggedAt', 'message', 'severity', 'reading']);
  });

  it('adds a series property with the type from the metadata and runs the query', async () => {
    const { query, onChange, onRunQuery } = await renderEditor({
      timeProperty: measuredAt,
      seriesProperties: [severity],
    });

    await openSeriesBy();
    await act(async () => fireEvent.click(screen.getByRole('option', { name: 'reading' })));

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith({ ...query, seriesProperties: [severity, reading] });
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it('removes a series property and keeps one which is missing in the metadata', async () => {
    const removed: Property = { name: 'removed', type: 'Edm.Int32' };
    const { query, onChange } = await renderEditor({
      timeProperty: measuredAt,
      seriesProperties: [removed, severity],
    });

    await openSeriesBy();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove severity' })));

    expect(onChange).toHaveBeenCalledWith({ ...query, seriesProperties: [removed] });
  });

  it.each([
    ['the same series properties', [severity, reading], [severity, reading], false],
    ['still no series property', undefined, [], false],
    ['another order', [severity, reading], [reading, severity], true],
    ['fewer series properties', [severity, reading], [severity], true],
    ['a replaced series property', [severity], [reading], true],
  ])('updates the query only for a changed selection, reported: %s', async (_, seriesProperties, reported, isChange) => {
    const { onChange, onRunQuery } = await renderEditor({ timeProperty: measuredAt, seriesProperties });

    jest.mocked(SeriesBySelect).mock.lastCall![0].onChange(reported);

    expect(onChange).toHaveBeenCalledTimes(isChange ? 1 : 0);
    expect(onRunQuery).toHaveBeenCalledTimes(isChange ? 1 : 0);
  });

  it('does not show the time property as selected series property', async () => {
    await renderEditor({ timeProperty: recordedOn, seriesProperties: [recordedOn, severity] });

    await openSeriesBy();

    expect(screen.getByRole('button', { name: 'Remove severity' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Remove recordedOn' })).toBeNull();
  });

  it.each([
    ['without time property', { timeProperty: null }],
    ['for the format Logs', { timeProperty: measuredAt, format: QueryFormat.Logs }],
    ['for the format Count', { timeProperty: measuredAt, format: QueryFormat.Count }],
  ])('hides the series properties %s', async (_, query) => {
    await renderEditor({ ...query, seriesProperties: [severity] });

    expect(screen.queryByLabelText('Series by')).toBeNull();
  });

  it('hides the selected properties and the row limit for the format Count', async () => {
    await renderEditor({ properties: [reading], format: QueryFormat.Count });

    expect(screen.queryByLabelText('Select property')).toBeNull();
    expect(screen.queryByRole('button', { name: '+ Select' })).toBeNull();
    expect(screen.queryByLabelText('Row limit')).toBeNull();
  });

  it('shows the row limit of the data source as placeholder', async () => {
    await renderEditor({}, undefined, 500);

    const input = screen.getByLabelText('Row limit');
    expect(input).toHaveValue(null);
    expect(input).toHaveAttribute('placeholder', '500');
  });

  it.each([QueryFormat.Auto, QueryFormat.Logs])('shows the row limit of the query for %s', async (format) => {
    await renderEditor({ format, rowLimit: 2500 }, undefined, 500);

    expect(screen.getByLabelText('Row limit')).toHaveValue(2500);
  });

  it.each([
    ['2500', 2500],
    ['', undefined],
    ['0', undefined],
    ['-5', undefined],
  ])('sets the row limit of the query to %p and runs the query only on leaving the field', async (value, expected) => {
    const { query, onChange, onRunQuery } = await renderEditor({ rowLimit: 100 });
    const input = screen.getByLabelText('Row limit');

    fireEvent.change(input, { target: { value } });

    expect(onChange).toHaveBeenCalledWith({ ...query, rowLimit: expected });
    expect(onRunQuery).not.toHaveBeenCalled();

    fireEvent.blur(input);

    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it.each([
    [
      'the reason from the backend',
      { status: 502, data: { message: 'the service returned status code 401, check the credentials' }, config: {} },
      'the service returned status code 401, check the credentials',
    ],
    ['the reason of another error', new Error('Network error'), 'Network error'],
    ['where to look without data', { status: 502, data: undefined, config: {} }, seeLog],
    ['where to look without a reason', undefined, seeLog],
  ])('shows %s if the metadata cannot be loaded', async (_, error, expected) => {
    const getResource = jest.fn().mockRejectedValue(error);

    await renderEditor({}, getResource);

    expect(screen.getByRole('alert')).toHaveTextContent(new RegExp(`^Failed to load metadata${expected}$`));
    expect(getResource).toHaveBeenCalledWith('metadata', undefined, { showErrorAlert: false });
  });
});
