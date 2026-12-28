import React, { PureComponent } from 'react';
import { Alert, Button, InlineFormLabel, LegacyForms, Input, RadioButtonGroup } from '@grafana/ui';
import { CoreApp, QueryEditorProps, SelectableValue } from '@grafana/data';
import { isFetchError } from '@grafana/runtime';
import { ODataSource } from '../DataSource';
import {
  EntitySet,
  Metadata,
  ODataOptions,
  ODataQuery,
  OrderDirection,
  Property,
  FilterOperators,
  QueryFormat,
} from '../types';
import { SeriesBySelect } from './SeriesBySelect';

const { Select } = LegacyForms;

type Props = QueryEditorProps<ODataSource, ODataQuery, ODataOptions> & { isVariable?: boolean };

interface State {
  metadata: Metadata | undefined;
  entitySets: Array<SelectableValue<EntitySet>>;
  timeProperties: Array<SelectableValue<Property>>;
  textProperties: Array<SelectableValue<Property>>;
  allProperties: Array<SelectableValue<Property>>;
  sortableProperties: Array<SelectableValue<Property>>;
  filterOperators: Array<SelectableValue<string>>;
  metadataError: string | undefined;
}

enum PropertyKind {
  Time = 1,
  All = 2,
  Text = 3,
  Sortable = 4,
}

const sortableTypes = [
  'Edm.String',
  'Edm.Boolean',
  'Edm.Guid',
  'Edm.Byte',
  'Edm.SByte',
  'Edm.Int16',
  'Edm.Int32',
  'Edm.Int64',
  'Edm.Single',
  'Edm.Double',
  'Edm.Decimal',
  'Edm.Date',
  'Edm.DateTime',
  'Edm.DateTimeOffset',
  'Edm.TimeOfDay',
  'Edm.Time',
  'Edm.Duration',
];

const isSortable = (metadata: Metadata, type: string) =>
  sortableTypes.includes(type) ||
  (metadata.enumTypes ?? []).includes(type) ||
  sortableTypes.includes(metadata.typeDefinitions?.[type] ?? '');

const formatOptions: Array<SelectableValue<QueryFormat>> = [
  { label: 'Auto', value: QueryFormat.Auto },
  { label: 'Logs', value: QueryFormat.Logs },
  { label: 'Count', value: QueryFormat.Count },
];

const directionOptions: Array<SelectableValue<OrderDirection>> = [
  { label: 'Asc', value: OrderDirection.Asc },
  { label: 'Desc', value: OrderDirection.Desc },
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
      sortableProperties: [],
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
        sortableProperties: this.mapProperties(metadata, entityType, PropertyKind.Sortable),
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
    const withoutNone = propertyKind === PropertyKind.All || propertyKind === PropertyKind.Sortable;
    return (withoutNone ? [] : [{ label: '(None)', value: undefined as Property | undefined }])
      .concat(metadata.entityTypes[entityType].properties
        .filter(property =>
          propertyKind === PropertyKind.All ||
          (propertyKind === PropertyKind.Time && (property.type === 'Edm.DateTimeOffset' || property.type === 'Edm.DateTime' || property.type === 'Edm.Date')) ||
          (propertyKind === PropertyKind.Text && property.type === 'Edm.String') ||
          (propertyKind === PropertyKind.Sortable && isSortable(metadata, property.type))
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
      orderBy: [],
    };
    this.setState(
      {
        timeProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.Time),
        textProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.Text),
        allProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.All),
        sortableProperties: this.mapProperties(metadata, entitySet?.entityType, PropertyKind.Sortable),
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

  onTopChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const top = parseInt(event.currentTarget.value, 10);
    const { query } = this.props;
    const updatedQuery: ODataQuery = { ...query, top: top > 0 ? top : undefined };
    if (top > 0 && query.timeProperty && !query.orderBy?.some((key) => key.property.name)) {
      updatedQuery.orderBy = [{ property: query.timeProperty, direction: OrderDirection.Desc }];
    }
    this.props.onChange(updatedQuery);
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

  addOrderByKey = () => {
    const orderBy = [
      ...(this.props.query.orderBy ?? []),
      { property: { name: '', type: '' }, direction: OrderDirection.Asc },
    ];
    this.props.onChange({ ...this.props.query, orderBy });
  };

  removeOrderByKey = (index: number) => {
    const orderBy = [...this.props.query.orderBy!];
    orderBy.splice(index, 1);
    this.update({ ...this.props.query, orderBy });
  };

  onOrderByPropertyChange = (option: SelectableValue<Property> | null, index: number) => {
    const key = this.props.query.orderBy![index];
    if (option?.value?.name === key.property.name) {
      return;
    }
    const orderBy = [...this.props.query.orderBy!];
    orderBy[index] = { ...key, property: option?.value ?? { name: '', type: '' } };
    this.update({ ...this.props.query, orderBy });
  };

  onOrderByDirectionChange = (direction: OrderDirection, index: number) => {
    const orderBy = [...this.props.query.orderBy!];
    orderBy[index] = { ...orderBy[index], direction };
    this.update({ ...this.props.query, orderBy });
  };

  onFilterValueChange = (value: string, index: number) => {
    const filterCondition = this.props.query.filterConditions![index];
    const filterConditions = [...this.props.query.filterConditions!];
    filterConditions[index] = { ...filterCondition, value };
    this.props.onChange({ ...this.props.query, filterConditions });
  };

  render() {
    const {
      entitySets,
      timeProperties,
      textProperties,
      allProperties,
      sortableProperties,
      filterOperators,
      metadataError,
    } = this.state;
    const { timeProperty, seriesProperties = [], top } = this.props.query;
    const isNotTimeProperty = (property: Property) => property.name !== timeProperty?.name;
    const { isVariable } = this.props;
    const [valueProperty, textProperty] = this.props.query.properties ?? [];
    const format = this.props.query.format ?? QueryFormat.Auto;
    const topCountsAllSeries =
      this.props.app === CoreApp.UnifiedAlerting &&
      format === QueryFormat.Auto &&
      !!timeProperty &&
      !!top &&
      seriesProperties.some(isNotTimeProperty);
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
    const listOrderBy = this.props.query.orderBy?.map((key, index) => (
      <div key={index} className="gf-form-inline">
        <div className="gf-form">
          <InlineFormLabel
            width={8}
            tooltip="Sorts the entities on the service and decides which ones Top returns. With the format Auto and a time property, the panel shows them ordered by time."
          >
            Order by
          </InlineFormLabel>
          <Select
            value={sortableProperties.find((item) => item.value?.name === key.property.name)}
            isClearable={true}
            placeholder="(Property)"
            aria-label="Order by property"
            onChange={(item) => this.onOrderByPropertyChange(item, index)}
            options={sortableProperties}
          />
        </div>
        <div className="gf-form">
          <RadioButtonGroup
            aria-label="Order direction"
            options={directionOptions}
            value={key.direction}
            onChange={(direction) => this.onOrderByDirectionChange(direction, index)}
          />
          <Button variant={'secondary'} aria-label="Remove order by" onClick={() => this.removeOrderByKey(index)}>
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
        {!isVariable && format !== QueryFormat.Count && (
          <>
            {listOrderBy}
            <div className={'gf-form'}>
              <Button variant={'secondary'} onClick={this.addOrderByKey}>
                + Order by
              </Button>
            </div>
          </>
        )}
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
              <div style={{ display: 'flex', flexWrap: 'wrap' }}>
                <div className="gf-form">
                  <InlineFormLabel
                    width={8}
                    tooltip="The query returns at most this many entities, the first ones in the order of Order by. Without Order by, the service chooses which entities it returns. Top counts the entities of all series together. Without a value, the query returns all matching entities up to the row limit."
                  >
                    Top
                  </InlineFormLabel>
                  <Input
                    type="number"
                    min={1}
                    width={12}
                    aria-label="Top"
                    value={this.props.query.top ?? ''}
                    onChange={this.onTopChange}
                    onBlur={this.props.onRunQuery}
                  />
                </div>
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
              </div>
            )}
          </div>
        )}
        {topCountsAllSeries && (
          <Alert title="Top counts the entities of all series together" severity="warning">
            A series that is missing from the result resolves its alert. Narrow the time range instead.
          </Alert>
        )}
      </div>
    );
  }
}
