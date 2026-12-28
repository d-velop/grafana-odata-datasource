import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { ODataSource } from '../DataSource';
import { Metadata, ODataQuery, Property } from '../types';
import { VariableQueryEditor } from './VariableQueryEditor';

const id: Property = { name: 'id', type: 'Edm.Guid' };
const name: Property = { name: 'name', type: 'Edm.String' };
const none: Property = { name: '', type: '' };
const metadata: Metadata = {
  entityTypes: { 'Test.Room': { name: 'Room', qualifiedName: 'Test.Room', properties: [id, name] } },
  entitySets: { Rooms: { name: 'Rooms', entityType: 'Test.Room' } },
};

async function renderEditor(query: Partial<ODataQuery>) {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const datasource = { getResource: jest.fn().mockResolvedValue(metadata) } as unknown as ODataSource;
  const fullQuery = { refId: 'A', entitySet: metadata.entitySets.Rooms, ...query };
  render(<VariableQueryEditor datasource={datasource} query={fullQuery} onChange={onChange} onRunQuery={onRunQuery} />);
  await act(async () => {});
  return { query: fullQuery, onChange, onRunQuery };
}

function choose(label: string, option: string) {
  const input = screen.getByLabelText(label);
  fireEvent.focus(input);
  fireEvent.keyDown(input, { key: 'ArrowDown', code: 'ArrowDown', keyCode: 40 });
  fireEvent.click(screen.getByRole('option', { name: option }));
}

function clear(label: string) {
  const input = screen.getByLabelText(label);
  fireEvent.focus(input);
  fireEvent.keyDown(input, { key: 'Delete' });
}

describe('VariableQueryEditor', () => {
  it('shows value and text instead of the options for panels', async () => {
    await renderEditor({ properties: [id, name], timeProperty: name });

    expect(screen.getByText('id')).toBeInTheDocument();
    expect(screen.getByText('name')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '+ Filter condition' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '+ Select' })).toBeNull();
    expect(screen.queryByLabelText('Select property')).toBeNull();
    expect(screen.queryByLabelText('Series by')).toBeNull();
    expect(screen.queryByRole('radiogroup')).toBeNull();
    expect(screen.queryByLabelText('Row limit')).toBeNull();
    expect(screen.queryByRole('button', { name: '+ Order by' })).toBeNull();
    expect(screen.queryByLabelText('Top')).toBeNull();
  });

  it('shows the value as text by default', async () => {
    await renderEditor({ properties: [id] });

    expect(screen.getByText('(Same as value)')).toBeInTheDocument();
  });

  it.each([
    ['the first value', undefined, () => choose('Value', 'id'), [id]],
    ['another value', [id, name], () => choose('Value', 'name'), [name, name]],
    ['the text', [id], () => choose('Text', 'name'), [id, name]],
    ['the text before the value', undefined, () => choose('Text', 'name'), [none, name]],
    ['no value', [id, name], () => clear('Value'), [none, name]],
    ['no text', [id, name], () => clear('Text'), [id]],
  ])('stores %s and runs the query', async (_, properties, action, expected) => {
    const { query, onChange, onRunQuery } = await renderEditor({ properties });

    action();

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange.mock.calls[0][0]).toStrictEqual({ ...query, properties: expected });
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });
});
