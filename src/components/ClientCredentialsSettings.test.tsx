import { DataSourceSettings } from '@grafana/data';
import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { ODataOptions, ODataSecureJsonData } from '../types';
import { ClientCredentialsSettings } from './ClientCredentialsSettings';

const jsonData = {
  urlSpaceEncoding: '%20',
  oauth2ClientCredentials: true,
  oauth2TokenUrl: 'https://login.example.com/token',
  oauth2ClientId: 'grafana',
};

function renderSettings(secretConfigured: boolean, settings: Partial<ODataOptions> = jsonData) {
  const onOptionsChange = jest.fn();
  const options = {
    id: 1,
    uid: 'uid',
    type: 'dvelop-odata-datasource',
    name: 'OData',
    url: 'http://localhost/odata',
    jsonData: settings,
    secureJsonFields: { oauth2ClientSecret: secretConfigured },
  } as unknown as DataSourceSettings<ODataOptions, ODataSecureJsonData>;
  render(<ClientCredentialsSettings options={options} onOptionsChange={onOptionsChange} />);
  return { options, onOptionsChange };
}

describe('ClientCredentialsSettings', () => {
  it('resets the configured client secret', () => {
    const { options, onOptionsChange } = renderSettings(true);

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));

    expect(onOptionsChange).toHaveBeenCalledWith({
      ...options,
      secureJsonData: { oauth2ClientSecret: '' },
      secureJsonFields: { oauth2ClientSecret: false },
    });
  });

  it('stores a new client secret without changing the other settings', () => {
    const { options, onOptionsChange } = renderSettings(false);

    fireEvent.change(document.getElementById('oauth2-client-secret')!, { target: { value: 'secret' } });

    expect(onOptionsChange).toHaveBeenCalledWith({
      ...options,
      secureJsonData: { oauth2ClientSecret: 'secret' },
      secureJsonFields: { oauth2ClientSecret: false },
    });
  });

  it('hides the fields while client credentials are switched off', () => {
    renderSettings(false, { urlSpaceEncoding: '%20', oauth2ClientCredentials: false });

    expect(document.getElementById('oauth2-token-url')).toBeNull();
    expect(document.getElementById('oauth2-client-secret')).toBeNull();
  });
});
