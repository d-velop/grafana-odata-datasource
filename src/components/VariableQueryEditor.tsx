import { QueryEditorProps } from '@grafana/data';
import React from 'react';
import type { ODataSource } from '../DataSource';
import { ODataOptions, ODataQuery } from '../types';
import { QueryEditor } from './QueryEditor';

type Props = QueryEditorProps<ODataSource, ODataQuery, ODataOptions>;

export function VariableQueryEditor(props: Props) {
  return <QueryEditor {...props} isVariable />;
}
