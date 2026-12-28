import {
  DataSourcePluginOptionsEditorProps,
  InternalTimeZones,
  SelectableValue
} from '@grafana/data';
import {
  DataSourceHttpSettings,
  FieldSet,
  InlineField,
  InlineFieldRow,
  InlineSwitch,
  Input,
  Select,
  TimeZonePicker
} from '@grafana/ui';
import React, {ComponentType, useCallback} from 'react';
import {defaultRowLimit, ODataOptions, ODataSecureJsonData, URLSpaceEncoding, ODataVersion} from '../types';
import {ClientCredentialsSettings} from './ClientCredentialsSettings';

type Props = DataSourcePluginOptionsEditorProps<ODataOptions, ODataSecureJsonData>;

export const ConfigEditor: ComponentType<Props> = ({ options, onOptionsChange }) => {
  const onURLSpaceEncodingChange = useCallback((option: SelectableValue<URLSpaceEncoding>) => {
      const urlSpaceEncoding = option.value;
      onOptionsChange({
        ...options,
        jsonData: {
          ...options.jsonData,
          urlSpaceEncoding: urlSpaceEncoding || '+',
        },
      });
  }, [onOptionsChange, options]);

  const onStableOrderChange = useCallback((stableOrder: boolean) => {
    onOptionsChange({
      ...options,
      jsonData: {
        ...options.jsonData,
        stableOrder,
      },
    });
  }, [onOptionsChange, options]);

  const urlSpaceEncodings = Object.entries(URLSpaceEncoding)
    .map(([label, value]) => ({ label: `${label} (${value})`, value: value }));

  const onODataVersionChange = useCallback((option: SelectableValue<ODataVersion>) => {
    const odataVersion = option.value;
    onOptionsChange({
      ...options,
      jsonData: {
        ...options.jsonData,
        odataVersion: odataVersion || ODataVersion.Auto,
      },
    });
  }, [onOptionsChange, options]);

  const onDateTimeTimezoneChange = useCallback((dateTimeTimezone?: string) => {
    onOptionsChange({
      ...options,
      jsonData: {
        ...options.jsonData,
        dateTimeTimezone,
      },
    });
  }, [onOptionsChange, options]);

  const onRowLimitChange = useCallback((event: React.ChangeEvent<HTMLInputElement>) => {
    const rowLimit = parseInt(event.currentTarget.value, 10);
    onOptionsChange({
      ...options,
      jsonData: {
        ...options.jsonData,
        rowLimit: rowLimit > 0 ? rowLimit : undefined,
      },
    });
  }, [onOptionsChange, options]);

  const odataVersions = Object.entries(ODataVersion)
    .map(([label, value]) => ({ label: label, value: value }));

  return (
    <>
      <DataSourceHttpSettings
        defaultUrl={'http://localhost:5000/odata'}
        dataSourceConfig={options}
        showAccessOptions={false}
        onChange={onOptionsChange}
      />
      <ClientCredentialsSettings options={options} onOptionsChange={onOptionsChange} />
      <div className='gf-form-group'>
        <h3 className='page-heading'>Additional settings</h3>
        <FieldSet>
          <InlineFieldRow>
            <InlineField
              label='OData version'
              labelWidth={26}
              tooltip={
                <p>
                  <i>Auto</i> detects the OData version from the responses of the service. Select a version if the
                  detection does not work for your service.
                </p>
              }>
              <Select
                inputId='config-odata-version'
                options={odataVersions}
                value={options.jsonData.odataVersion || ODataVersion.Auto}
                className='width-10'
                onChange={onODataVersionChange}
              />
            </InlineField>
          </InlineFieldRow>
          <InlineFieldRow>
            <InlineField
              label='Time zone of Edm.DateTime'
              labelWidth={26}
              tooltip={
                <p>
                  Values of type <code>Edm.DateTime</code> in OData V2 and V3 do not contain a time zone. Select the
                  time zone in which the service stores them.
                </p>
              }>
              <TimeZonePicker
                inputId='config-date-time-timezone'
                includeInternal={[InternalTimeZones.utc]}
                value={options.jsonData.dateTimeTimezone || InternalTimeZones.utc}
                width={40}
                onChange={onDateTimeTimezoneChange}
              />
            </InlineField>
          </InlineFieldRow>
          <InlineFieldRow>
            <InlineField
              label='URL space encoding'
              labelWidth={26}
              tooltip={
                <p>
                  Select the standard for encoding spaces in URLs. <i>Percent</i> uses <code>%20</code> (see RFC 3986),
                  while <i>Plus</i> uses <code>+</code> (used in form data). E.g. <code>$filter=value%20EQ%201</code>
                  (Percent) and <code>`$filter=value+EQ+1`</code> (Plus).
                </p>
              }>
              <Select
                inputId='config-url-space-encoding'
                options={urlSpaceEncodings}
                value={options.jsonData.urlSpaceEncoding?.length > 0
                  ? urlSpaceEncodings.find((type) => type.value === options.jsonData.urlSpaceEncoding)
                  : URLSpaceEncoding.Plus}
                className='width-10'
                onChange={onURLSpaceEncodingChange}
              />
            </InlineField>
          </InlineFieldRow>
          <InlineFieldRow>
            <InlineField
              label='Stable order'
              labelWidth={26}
              tooltip={
                <p>
                  Adds the key properties to <i>Order by</i>, so that the service returns every entity exactly once
                  across pages. Turn it off if the service rejects ordering by its keys.
                </p>
              }>
              <InlineSwitch
                id='config-stable-order'
                value={options.jsonData.stableOrder ?? true}
                onChange={(event) => onStableOrderChange(event.currentTarget.checked)}
              />
            </InlineField>
          </InlineFieldRow>
          <InlineFieldRow>
            <InlineField
              label='Row limit'
              labelWidth={26}
              tooltip={
                <p>
                  Services may return large results in pages. A query loads further pages until it has at least this
                  many rows. Without a value, the limit is {defaultRowLimit}.
                </p>
              }>
              <Input
                id='config-row-limit'
                type='number'
                min={1}
                placeholder={String(defaultRowLimit)}
                value={options.jsonData.rowLimit ?? ''}
                width={20}
                onChange={onRowLimitChange}
              />
            </InlineField>
          </InlineFieldRow>
        </FieldSet>
      </div>
      </>
  );
};
