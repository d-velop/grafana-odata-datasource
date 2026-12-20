import { ComboboxOption, InlineFormLabel, MultiCombobox } from '@grafana/ui';
import React, { useId } from 'react';
import { Property } from '../types';

interface Props {
  properties: Property[];
  selected: Property[];
  onChange: (selected: Property[]) => void;
}

export function SeriesBySelect({ properties, selected, onChange }: Props) {
  const id = useId();

  const propertyOf = ({ value }: ComboboxOption<string>) =>
    [...properties, ...selected].find(({ name }) => name === value)!;

  return (
    <div className="gf-form" style={{ minWidth: 0 }}>
      <InlineFormLabel
        width={8}
        htmlFor={id}
        tooltip="Returns one series per value of the selected properties, e.g. one line per room in a time series panel"
      >
        Series by
      </InlineFormLabel>
      <div style={{ width: 320, minWidth: 0 }}>
        <MultiCombobox
          id={id}
          placeholder="(Property)"
          options={properties.map(({ name }) => ({ label: name, value: name }))}
          value={selected.map(({ name }) => name)}
          onChange={(options) => onChange(options.map(propertyOf))}
        />
      </div>
    </div>
  );
}
