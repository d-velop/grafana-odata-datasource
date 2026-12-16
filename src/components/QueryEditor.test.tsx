import { act, fireEvent, render, screen, within } from '@testing-library/react';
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

async function renderEditor(query: Partial<ODataQuery>, getResource = jest.fn().mockResolvedValue(metadata)) {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const datasource = { getResource } as unknown as ODataSource;
  render(
    <QueryEditor
      datasource={datasource}
      query={{ refId: 'A', entitySet: events, ...query }}
      onChange={onChange}
      onRunQuery={onRunQuery}
    />
  );
  await act(async () => {});
  return { onChange, onRunQuery };
}

function openSelect(label: string) {
  const input = screen.getByLabelText(label);
  fireEvent.focus(input);
  fireEvent.keyDown(input, { key: 'ArrowDown', code: 'ArrowDown', keyCode: 40 });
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
    const { onChange } = await renderEditor({});

    fireEvent.click(screen.getByRole('radio', { name: 'Count' }));

    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ format: QueryFormat.Count }));
  });

  it('hides the selected properties for the format Count', async () => {
    await renderEditor({ properties: [reading], format: QueryFormat.Count });

    expect(screen.queryByLabelText('Select property')).toBeNull();
    expect(screen.queryByRole('button', { name: '+ Select' })).toBeNull();
  });

  it('shows the error if the metadata cannot be loaded', async () => {
    await renderEditor({}, jest.fn().mockRejectedValue(new Error('Service unavailable')));

    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Failed to load metadata')).toBeInTheDocument();
    expect(within(alert).getByText('Service unavailable')).toBeInTheDocument();
  });
});
