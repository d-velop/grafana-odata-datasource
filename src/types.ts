import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export interface ODataQuery extends DataQuery {
  entitySet?: EntitySet;
  timeProperty?: Property | null;
  properties?: Property[];
  filterConditions?: FilterCondition[];
  format?: QueryFormat;
  logLineProperty?: Property | null;
  logLevelProperty?: Property | null;
  seriesProperties?: Property[];
  rowLimit?: number;
  orderBy?: OrderByKey[];
  top?: number;
}

export enum QueryFormat {
  Auto = 'Auto',
  Logs = 'Logs',
  Count = 'Count',
}

export const FilterOperators: string[] = ['eq', 'ne', 'gt', 'ge', 'lt', 'le'];

export interface ODataOptions extends DataSourceJsonData {
  urlSpaceEncoding: string;
  odataVersion?: ODataVersion;
  dateTimeTimezone?: string;
  oauth2ClientCredentials?: boolean;
  oauth2TokenUrl?: string;
  oauth2ClientId?: string;
  oauth2Scopes?: string;
  rowLimit?: number;
  stableOrder?: boolean;
}

export const defaultRowLimit = 10000;

export interface ODataSecureJsonData {
  oauth2ClientSecret?: string;
}

export enum URLSpaceEncoding {
  Plus = '+',
  Percent = '%20',
}

export enum ODataVersion {
  Auto = 'Auto',
  V2 = 'V2',
  V3 = 'V3',
  V4 = 'V4',
}

export interface Metadata {
  entityTypes: { [name: string]: EntityType };
  entitySets: { [name: string]: EntitySet };
  enumTypes?: string[];
  typeDefinitions?: { [name: string]: string };
}

export interface EntityType {
  name: string;
  qualifiedName: string;
  properties: Property[];
}

export interface EntitySet {
  name: string;
  entityType: string;
}

export interface Property {
  name: string;
  type: string;
}

export enum OrderDirection {
  Asc = 'asc',
  Desc = 'desc',
}

export interface OrderByKey {
  property: Property;
  direction: OrderDirection;
}

export interface FilterCondition {
  property: Property;
  operator: string;
  value: string;
  values?: string[];
}
