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
  render(<ConfigEditor options={options} onOptionsChange={onOptionsChange} />);
  return { options, onOptionsChange };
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
