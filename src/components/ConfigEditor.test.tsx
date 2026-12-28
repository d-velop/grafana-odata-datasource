import { DataSourceSettings } from '@grafana/data';
import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { ODataOptions } from '../types';
import { ConfigEditor } from './ConfigEditor';

const jsonDataOfRelease121 = { urlSpaceEncoding: '%20', oauthPassThru: true, httpHeaderName1: 'X-Custom', timeout: 30 };

function renderEditor(jsonData: object) {
  const onOptionsChange = jest.fn();
  const options = {
    id: 1,
    uid: 'uid',
    type: 'dvelop-odata-datasource',
    name: 'OData',
    url: 'http://localhost/odata',
    jsonData,
    secureJsonFields: {},
  } as unknown as DataSourceSettings<ODataOptions>;
  const { rerender } = render(<ConfigEditor options={options} onOptionsChange={onOptionsChange} />);
  return { options, onOptionsChange, rerender };
}

function choose(inputId: string, search: string) {
  const input = document.getElementById(inputId)!;
  fireEvent.focus(input);
  fireEvent.change(input, { target: { value: search } });
  fireEvent.keyDown(input, { key: 'Enter', code: 'Enter', keyCode: 13 });
}

describe('ConfigEditor', () => {
  it('shows the defaults for data sources of release 1.2.1 without changing them', () => {
    const { onOptionsChange } = renderEditor(jsonDataOfRelease121);

    expect(screen.getByText('Auto')).toBeInTheDocument();
    expect(screen.getByText('Coordinated Universal Time')).toBeInTheDocument();
    expect(screen.getByText('Percent (%20)')).toBeInTheDocument();
    expect(onOptionsChange).not.toHaveBeenCalled();
  });

  it('shows the defaults for a new data source', () => {
    renderEditor({});

    expect(screen.getByText('Auto')).toBeInTheDocument();
    expect(screen.getByText('Coordinated Universal Time')).toBeInTheDocument();
    expect(screen.getByText('Plus (+)')).toBeInTheDocument();
    expect(screen.getByRole('spinbutton', { name: 'Row limit' })).toHaveValue(null);
    expect(screen.getByRole('spinbutton', { name: 'Row limit' })).toHaveAttribute('placeholder', '10000');
  });

  it('shows the configured row limit', () => {
    renderEditor({ rowLimit: 500 });

    expect(screen.getByRole('spinbutton', { name: 'Row limit' })).toHaveValue(500);
  });

  it('empties the row limit when it is removed', () => {
    const { options, onOptionsChange, rerender } = renderEditor({ rowLimit: 500 });

    rerender(<ConfigEditor options={{ ...options, jsonData: {} as ODataOptions }} onOptionsChange={onOptionsChange} />);

    expect(screen.getByRole('spinbutton', { name: 'Row limit' })).toHaveValue(null);
  });

  it.each([
    ['2500', 2500],
    ['', undefined],
    ['0', undefined],
    ['-5', undefined],
  ])('changes only the row limit to %p', (value, expected) => {
    const { options, onOptionsChange } = renderEditor({ ...jsonDataOfRelease121, rowLimit: 500 });

    fireEvent.change(screen.getByRole('spinbutton', { name: 'Row limit' }), { target: { value } });

    expect(onOptionsChange).toHaveBeenCalledTimes(1);
    expect(onOptionsChange).toHaveBeenCalledWith({
      ...options,
      jsonData: { ...jsonDataOfRelease121, rowLimit: expected },
    });
  });

  it.each([
    ['release 1.2.1', jsonDataOfRelease121, true],
    ['a new data source', {}, true],
    ['stable order switched on', { stableOrder: true }, true],
    ['stable order switched off', { stableOrder: false }, false],
  ])('shows the stable order of %s', (_, jsonData, expected) => {
    renderEditor(jsonData);

    expect(document.getElementById('config-stable-order')).toHaveProperty('checked', expected);
  });

  it.each([
    [{}, false],
    [{ stableOrder: false }, true],
  ])('changes only the stable order of %p', (stableOrder, expected) => {
    const { options, onOptionsChange } = renderEditor({ ...jsonDataOfRelease121, ...stableOrder });

    fireEvent.click(document.getElementById('config-stable-order')!);

    expect(onOptionsChange).toHaveBeenCalledTimes(1);
    expect(onOptionsChange).toHaveBeenCalledWith({
      ...options,
      jsonData: { ...jsonDataOfRelease121, stableOrder: expected },
    });
  });

  it.each([
    ['config-odata-version', 'V2', { odataVersion: 'V2' }],
    ['config-date-time-timezone', 'Zurich', { dateTimeTimezone: 'Europe/Zurich' }],
    ['config-url-space-encoding', 'Plus', { urlSpaceEncoding: '+' }],
  ])('changes only the setting of %s', (inputId, search, expected) => {
    const { options, onOptionsChange } = renderEditor(jsonDataOfRelease121);

    choose(inputId, search);

    expect(onOptionsChange).toHaveBeenCalledTimes(1);
    expect(onOptionsChange).toHaveBeenCalledWith({ ...options, jsonData: { ...jsonDataOfRelease121, ...expected } });
  });
});
