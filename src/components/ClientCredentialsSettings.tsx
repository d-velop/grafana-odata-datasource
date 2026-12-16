import { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import { FieldSet, InlineField, InlineSwitch, Input, SecretInput } from '@grafana/ui';
import React from 'react';
import { ODataOptions, ODataSecureJsonData } from '../types';

type Props = DataSourcePluginOptionsEditorProps<ODataOptions, ODataSecureJsonData>;

const labelWidth = 26;
const inputWidth = 60;

export function ClientCredentialsSettings({ options, onOptionsChange }: Props) {
  const { jsonData, secureJsonData, secureJsonFields } = options;

  const updateJsonData = (changes: Partial<ODataOptions>) =>
    onOptionsChange({ ...options, jsonData: { ...jsonData, ...changes } });

  const updateClientSecret = (clientSecret: string) =>
    onOptionsChange({
      ...options,
      secureJsonData: { ...secureJsonData, oauth2ClientSecret: clientSecret },
      secureJsonFields: { ...secureJsonFields, oauth2ClientSecret: false },
    });

  return (
    <div className="gf-form-group">
      <h3 className="page-heading">OAuth2 client credentials</h3>
      <FieldSet>
        <InlineField
          label="Client credentials"
          labelWidth={labelWidth}
          tooltip="Request an access token with the OAuth2 client credentials grant and send it with every request to the OData service"
        >
          <InlineSwitch
            id="oauth2-client-credentials"
            value={jsonData.oauth2ClientCredentials ?? false}
            onChange={(event) => updateJsonData({ oauth2ClientCredentials: event.currentTarget.checked })}
          />
        </InlineField>
        {jsonData.oauth2ClientCredentials && (
          <>
            <InlineField label="Token URL" labelWidth={labelWidth} tooltip="Token endpoint of the identity provider">
              <Input
                id="oauth2-token-url"
                width={inputWidth}
                placeholder="https://login.microsoftonline.com/<tenant>/oauth2/v2.0/token"
                value={jsonData.oauth2TokenUrl ?? ''}
                onChange={(event) => updateJsonData({ oauth2TokenUrl: event.currentTarget.value })}
              />
            </InlineField>
            <InlineField label="Client ID" labelWidth={labelWidth}>
              <Input
                id="oauth2-client-id"
                width={inputWidth}
                value={jsonData.oauth2ClientId ?? ''}
                onChange={(event) => updateJsonData({ oauth2ClientId: event.currentTarget.value })}
              />
            </InlineField>
            <InlineField label="Client secret" labelWidth={labelWidth}>
              <SecretInput
                id="oauth2-client-secret"
                width={inputWidth}
                isConfigured={secureJsonFields?.oauth2ClientSecret ?? false}
                value={secureJsonData?.oauth2ClientSecret ?? ''}
                onReset={() => updateClientSecret('')}
                onChange={(event) => updateClientSecret(event.currentTarget.value)}
              />
            </InlineField>
            <InlineField
              label="Scopes"
              labelWidth={labelWidth}
              tooltip="Separated by spaces, e.g. api://<application ID>/.default for Azure AD"
            >
              <Input
                id="oauth2-scopes"
                width={inputWidth}
                value={jsonData.oauth2Scopes ?? ''}
                onChange={(event) => updateJsonData({ oauth2Scopes: event.currentTarget.value })}
              />
            </InlineField>
          </>
        )}
      </FieldSet>
    </div>
  );
}
