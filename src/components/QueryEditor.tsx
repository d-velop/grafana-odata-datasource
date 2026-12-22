import React, { PureComponent } from 'react';
import { Alert, Button, InlineFormLabel, LegacyForms, Input, RadioButtonGroup } from '@grafana/ui';
import { QueryEditorProps, SelectableValue } from '@grafana/data';
import { isFetchError } from '@grafana/runtime';
import { ODataSource } from '../DataSource';
import { EntitySet, Metadata, ODataOptions, ODataQuery, Property, FilterOperators, QueryFormat } from '../types';
import { SeriesBySelect } from './SeriesBySelect';

const { Select } = LegacyForms;

type Props = QueryEditorProps<ODataSource, ODataQuery, ODataOptions> & { isVariable?: boolean };

interface State {
  metadata: Metadata | undefined;
  entitySets: Array<SelectableValue<EntitySet>>;
  timeProperties: Array<SelectableValue<Property>>;
  textProperties: Array<SelectableValue<Property>>;
  allProperties: Array<SelectableValue<Property>>;
  filterOperators: Array<SelectableValue<string>>;
  metadataError: string | undefined;
}

enum PropertyKind {
  Time = 1,
  All = 2,
  Text = 3,
}

const formatOptions: Array<SelectableValue<QueryFormat>> = [
  { label: 'Auto', value: QueryFormat.Auto },
  { label: 'Logs', value: QueryFormat.Logs },
  { label: 'Count', value: QueryFormat.Count },
];

export class QueryEditor extends PureComponent<Props, State> {
  dataSource: ODataSource;

  constructor(props: Props) {
    super(props);
    this.dataSource = this.props.datasource;
    this.state = {
      metadata: undefined,
      entitySets: [],
      timeProperties: [],
      textProperties: [],
      allProperties: [],
      filterOperators: [],
      metadataError: undefined,
    };
  }

  componentDidMount() {
    this.dataSource.getResource('metadata', undefined, { showErrorAlert: false }).then((metadata: Metadata) => {
      const entityType = this.props.query.entitySet?.entityType;
      this.setState({
        metadata: metadata,
        entitySets: Object.values(metadata.entitySets).map((entitySet) => ({
          label: entitySet.name,
          value: entitySet,
        })),
        timeProperties: this.mapProperties(metadata, entityType, PropertyKind.Time),
        textProperties: this.mapProperties(metadata, entityType, PropertyKind.Text),
        allProperties: this.mapProperties(metadata, entityType, PropertyKind.All),
      });
    }).catch((err: unknown) => {
      const { message } = (isFetchError(err) ? err.data : err) ?? {};
      this.setState({ metadataError: message ?? 'The reason is unknown, see the Grafana log' });
    });
    const filterOperators: Array<SelectableValue<string>> = FilterOperators.map((operator) => ({
      label: operator,
      value: operator,
    }));
    this.setState({
      filterOperators: filterOperators,
    });
  }

  mapProperties(metadata: Metadata | undefined, entityType: string | undefined, propertyKind: PropertyKind) {
    if (!metadata || !entityType || !metadata.entityTypes[entityType]) {
      return [];
    }
    return (propertyKind === PropertyKind.All ? [] : [{ label: '(None)', value: undefined as Property | undefined }])
      .concat(metadata.entityTypes[entityType].properties
        .filter(property =>
          propertyKind === PropertyKind.All ||
          (propertyKind === PropertyKind.Time && (property.type === 'Edm.DateTimeOffset' || property.type === 'Edm.DateTime' || property.type === 'Edm.Date')) ||
          (propertyKind === PropertyKind.Text && property.type === 'Edm.String')
        )
        .map(property => ({
          label: property.name,
          value: property,
        }))
      );
  }

  update = (updatedQuery: ODataQuery) => {
    this.props.onChange(updatedQuery);
    this.props.onRunQuery();
  };

  onEntitySetChange = (option: SelectableValue<EntitySet> | null) => {
    if (this.props.query.entitySet?.name === option?.value?.name) {
      return;
    }
    const { query } = this.props;
    const { metadata } = this.state;
    const entitySet = option?.value;
    const updatedQuery: ODataQuery = {
      ...query,
      entitySet,
      timeProperty: null,
      properties: [],
      logLineProperty: null,
      logLevelProperty: null,
      seriesProperties: [],
    };
    this.setState(
      {
        timeProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.Time),
        textProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.Text),
        allProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.All),
      },
      () => this.update(updatedQuery)
    );
  };

  onTimePropertyChange = (option: SelectableValue<Property> | null) => {
    if (this.props.query.timeProperty === option?.value) {
      return;
    }
    this.update({ ...this.props.query, timeProperty: option?.value });
  };

  onFormatChange = (format: QueryFormat) => {
    this.update({ ...this.props.query, format });
  };

  onRowLimitChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const rowLimit = parseInt(event.currentTarget.value, 10);
    this.props.onChange({ ...this.props.query, rowLimit: rowLimit > 0 ? rowLimit : undefined });
  };

  onLogLinePropertyChange = (option: SelectableValue<Property> | null) => {
    if (this.props.query.logLineProperty === option?.value) {
      return;
    }
    this.update({ ...this.props.query, logLineProperty: option?.value });
  };

  onLogLevelPropertyChange = (option: SelectableValue<Property> | null) => {
    if (this.props.query.logLevelProperty === option?.value) {
      return;
    }
    this.update({ ...this.props.query, logLevelProperty: option?.value });
  };

  onSeriesPropertiesChange = (seriesProperties: Property[]) => {
    const current = this.props.query.seriesProperties ?? [];
    if (current.length === seriesProperties.length && current.every(({ name }, i) => name === seriesProperties[i].name)) {
      return;
    }
    this.update({ ...this.props.query, seriesProperties });
  };

  onPropertyChange = (option: SelectableValue<Property> | null, index: number) => {
    if (this.props.query.properties![index] === option?.value) {
      return;
    }
    const properties = [...this.props.query.properties!];
    properties[index] = option?.value ?? { name: '', type: '' };
    this.update({ ...this.props.query, properties });
  };

  onVariableValueChange = (option: SelectableValue<Property> | null) => {
    const [, text] = this.props.query.properties ?? [];
    this.updateVariableProperties(option?.value, text);
  };

  onVariableTextChange = (option: SelectableValue<Property> | null) => {
    const [value] = this.props.query.properties ?? [];
    this.updateVariableProperties(value, option?.value);
  };

  updateVariableProperties = (value: Property | undefined, text: Property | undefined) => {
    const properties = [value ?? { name: '', type: '' }, ...(text ? [text] : [])];
    this.update({ ...this.props.query, properties });
  };

  addProperty = () => {
    const properties = [...(this.props.query.properties ?? []), { name: '', type: '' }];
    this.props.onChange({ ...this.props.query, properties });
  };

  removeProperty = (index: number) => {
    const properties = [...this.props.query.properties!];
    properties.splice(index, 1);
    this.update({ ...this.props.query, properties });
  };

  addFilterCondition = () => {
    const filterConditions = [
      ...(this.props.query.filterConditions ?? []),
      { property: { name: '', type: '' }, operator: '', value: '' },
    ];
    this.props.onChange({ ...this.props.query, filterConditions });
  };

  removeFilterCondition = (index: number) => {
    const filterConditions = [...this.props.query.filterConditions!];
    filterConditions.splice(index, 1);
    this.update({ ...this.props.query, filterConditions });
  };

  onFilterPropertyChange = (option: SelectableValue<Property> | null, index: number) => {
    const filterCondition = this.props.query.filterConditions![index];
    if (option?.value?.name === filterCondition.property.name) {
      return;
    }
    const property = option?.value
      ? { name: option.value.name, type: this.state.allProperties.find((item) => item.value?.name === option.value?.name)?.value?.type ?? '' }
      : { name: '', type: '' };
    const filterConditions = [...this.props.query.filterConditions!];
    filterConditions[index] = { ...filterCondition, property };
    this.update({ ...this.props.query, filterConditions });
  };

  onFilterOperatorChange = (option: SelectableValue<string> | null, index: number) => {
    const filterCondition = this.props.query.filterConditions![index];
    const operator = option?.value ?? '';
    if (operator === filterCondition.operator) {
      return;
    }
    const filterConditions = [...this.props.query.filterConditions!];
    filterConditions[index] = { ...filterCondition, operator };
    this.update({ ...this.props.query, filterConditions });
  };

  onFilterValueChange = (value: string, index: number) => {
    const filterCondition = this.props.query.filterConditions![index];
    const filterConditions = [...this.props.query.filterConditions!];
    filterConditions[index] = { ...filterCondition, value };
    this.props.onChange({ ...this.props.query, filterConditions });
  };

  render() {
    const { entitySets, timeProperties, textProperties, allProperties, filterOperators, metadataError } = this.state;
    const { timeProperty, seriesProperties = [] } = this.props.query;
    const isNotTimeProperty = (property: Property) => property.name !== timeProperty?.name;
    const { isVariable } = this.props;
    const [valueProperty, textProperty] = this.props.query.properties ?? [];
    const format = this.props.query.format ?? QueryFormat.Auto;
    if (metadataError) {
      return <Alert title="Failed to load metadata" severity="error">{metadataError}</Alert>;
    }
    const listProperties = this.props.query.properties?.map((selectedProperty, index) => (
        <div key={index} className={'gf-form'}>
          <InlineFormLabel width={8} tooltip={'Add select'}>
            Select
          </InlineFormLabel>
          <Select
            value={allProperties.find((item) => item.value?.name === this.props.query.properties?.[index].name)}
            isClearable={true}
            placeholder="(Property)"
            aria-label="Select property"
            onChange={(item) => this.onPropertyChange(item, index)}
            options={allProperties}
          />
          <Button variant={'secondary'} onClick={() => this.removeProperty(index)}>
            -
          </Button>
        </div>
    ));
    const listFilters = this.props.query.filterConditions?.map((filterCondition, index) => (
        <div key={index} className="gf-form-inline">
          <div className={'gf-form'}>
            <InlineFormLabel width={8} tooltip={'Add filter condition'}>
              {index === 0 ? 'Filter' : 'AND'}
            </InlineFormLabel>
            <Select
              value={allProperties.find(
                (item) => item.value?.name === this.props.query.filterConditions?.[index].property.name
              )}
              isClearable={true}
              placeholder="(Property)"
              aria-label="Filter property"
              onChange={(item) => this.onFilterPropertyChange(item, index)}
              options={allProperties}
            />
          </div>
          <div className="gf-form" style={{ flex: '0 0 112px' }}>
            <Select
              value={
                filterCondition.operator
                  ? { label: filterCondition.operator, value: filterCondition.operator }
                  : undefined
              }
              isClearable={true}
              placeholder="(Operator)"
              aria-label="Filter operator"
              onChange={(item) => this.onFilterOperatorChange(item, index)}
              options={filterOperators}
            />
          </div>
          <div className="gf-form" style={{ flex: '1 1 200px' }}>
            <Input
              required={true}
              value={filterCondition.value}
              type="text"
              placeholder="(value)"
              aria-label="Filter value"
              onChange={(item) => this.onFilterValueChange(item.currentTarget.value, index)}
              onBlur={this.props.onRunQuery}
            />
            <Button variant={'secondary'} onClick={() => this.removeFilterCondition(index)}>
              -
            </Button>
          </div>
        </div>
    ));
    return (
      <div>
        <div className="gf-form-inline">
          <div className="gf-form">
            <InlineFormLabel width={8} tooltip="Select an entity set for a list of available metrics.">
              Entity set
            </InlineFormLabel>
            <Select
              value={entitySets.find((o) => o.value?.name === this.props.query.entitySet?.name)}
              isClearable={true}
              placeholder="(Entity set)"
              aria-label="Entity set"
              onChange={this.onEntitySetChange}
              options={entitySets}
            />
          </div>
          <div className="gf-form">
            <InlineFormLabel width={8} tooltip="Time property">
              Time property
            </InlineFormLabel>
            <Select
              value={timeProperties.find((o) => o.value?.name === this.props.query.timeProperty?.name)}
              isClearable={true}
              placeholder="(Property)"
              aria-label="Time property"
              onChange={this.onTimePropertyChange}
              options={timeProperties}
            />
          </div>
        </div>
        {isVariable && (
          <div className="gf-form-inline">
            <div className="gf-form">
              <InlineFormLabel width={8} tooltip="Property whose values the variable gets, they are used in filters">
                Value
              </InlineFormLabel>
              <Select
                value={allProperties.find((item) => item.value?.name === valueProperty?.name)}
                isClearable={true}
                placeholder="(Property)"
                aria-label="Value"
                onChange={this.onVariableValueChange}
                options={allProperties}
              />
            </div>
            <div className="gf-form">
              <InlineFormLabel width={8} tooltip="Property shown in the list of the variable instead of the value">
                Text
              </InlineFormLabel>
              <Select
                value={allProperties.find((item) => item.value?.name === textProperty?.name)}
                isClearable={true}
                placeholder="(Same as value)"
                aria-label="Text"
                onChange={this.onVariableTextChange}
                options={allProperties}
              />
            </div>
          </div>
        )}
        {!isVariable && format !== QueryFormat.Count && (
          <>
            {listProperties}
            <div className="gf-form-inline">
              <div className={'gf-form'}>
                <Button variant={'secondary'} onClick={this.addProperty}>
                  + Select
                </Button>
              </div>
            </div>
          </>
        )}
        {listFilters}
        <div className={'gf-form'}>
          <Button variant={'secondary'} onClick={this.addFilterCondition}>
            + Filter condition
          </Button>
        </div>
        {!isVariable && (
          <div className="gf-form-inline">
            <div className="gf-form">
              <InlineFormLabel
                width={8}
                tooltip="Logs shows the result as log lines in Explore, Count returns the number of matching entities"
              >
                Format
              </InlineFormLabel>
              <RadioButtonGroup
                aria-label="Format"
                options={formatOptions}
                value={format}
                onChange={this.onFormatChange}
              />
            </div>
            {format === QueryFormat.Auto && timeProperty && (
              <SeriesBySelect
                properties={allProperties.map((item) => item.value!).filter(isNotTimeProperty)}
                selected={seriesProperties.filter(isNotTimeProperty)}
                onChange={this.onSeriesPropertiesChange}
              />
            )}
            {format === QueryFormat.Logs && (
              <>
                <div className="gf-form">
                  <InlineFormLabel width={8} tooltip="Property shown as log line">
                    Log line
                  </InlineFormLabel>
                  <Select
                    value={textProperties.find((o) => o.value?.name === this.props.query.logLineProperty?.name)}
                    isClearable={true}
                    placeholder="(Property)"
                    aria-label="Log line"
                    onChange={this.onLogLinePropertyChange}
                    options={textProperties}
                  />
                </div>
                <div className="gf-form">
                  <InlineFormLabel width={8} tooltip="Property used as log level">
                    Log level
                  </InlineFormLabel>
                  <Select
                    value={textProperties.find((o) => o.value?.name === this.props.query.logLevelProperty?.name)}
                    isClearable={true}
                    placeholder="(Property)"
                    aria-label="Log level"
                    onChange={this.onLogLevelPropertyChange}
                    options={textProperties}
                  />
                </div>
              </>
            )}
            {format !== QueryFormat.Count && (
              <div className="gf-form">
                <InlineFormLabel
                  width={8}
                  tooltip="Services may return large results in pages. The query loads further pages until it has at least this many rows. Without a value, the row limit of the data source applies."
                >
                  Row limit
                </InlineFormLabel>
                <Input
                  type="number"
                  min={1}
                  width={12}
                  aria-label="Row limit"
                  placeholder={String(this.props.datasource.rowLimit)}
                  value={this.props.query.rowLimit ?? ''}
                  onChange={this.onRowLimitChange}
                  onBlur={this.props.onRunQuery}
                />
              </div>
            )}
          </div>
        )}
      </div>
    );
  }
}
