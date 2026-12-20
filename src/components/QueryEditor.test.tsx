import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { ODataSource } from '../DataSource';
import { Metadata, ODataQuery, Property, QueryFormat } from '../types';
import { QueryEditor } from './QueryEditor';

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

async function renderEditor(query: Partial<ODataQuery>, getResource = jest.fn().mockResolvedValue(metadata)) {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const datasource = { getResource } as unknown as ODataSource;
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

function optionLabels() {
  return screen.getAllByRole('option').map((option) => option.textContent);
}

function choose(label: string, option: string) {
  openSelect(label);
  fireEvent.click(screen.getByRole('option', { name: option }));
}

describe('QueryEditor', () => {
  it('resets the selections of the previous entity set when the entity set changes', async () => {
    const { onChange } = await renderEditor({
      timeProperty: measuredAt,
      properties: [reading],
      format: QueryFormat.Logs,
      logLineProperty: message,
      logLevelProperty: severity,
    });

    choose('Entity set', 'Rooms');

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        entitySet: metadata.entitySets.Rooms,
        timeProperty: null,
        properties: [],
        logLineProperty: null,
        logLevelProperty: null,
      })
    );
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
      { entitySet: undefined, timeProperty: null, properties: [], logLineProperty: null, logLevelProperty: null },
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

  it('hides the selected properties for the format Count', async () => {
    await renderEditor({ properties: [reading], format: QueryFormat.Count });

    expect(screen.queryByLabelText('Select property')).toBeNull();
    expect(screen.queryByRole('button', { name: '+ Select' })).toBeNull();
  });

  it.each([
    ['the reason', new Error('Service unavailable'), 'Service unavailable'],
    ['a general message without a reason', undefined, 'Failed to load metadata'],
  ])('shows %s if the metadata cannot be loaded', async (_, error, expected) => {
    await renderEditor({}, jest.fn().mockRejectedValue(error));

    expect(screen.getByRole('alert')).toHaveTextContent(new RegExp(`^Failed to load metadata${expected}$`));
  });
});
