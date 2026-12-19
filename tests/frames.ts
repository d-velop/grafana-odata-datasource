import { DataFrameJSON } from '@grafana/data';

export function valuesOf(frame: DataFrameJSON, fieldName: string): unknown[] {
  const index = frame.schema!.fields.findIndex((field) => field.name === fieldName);
  return frame.data!.values[index];
}
