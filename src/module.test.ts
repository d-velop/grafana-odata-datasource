import { ConfigEditor } from './components/ConfigEditor';
import { QueryEditor } from './components/QueryEditor';
import { ODataSource } from './DataSource';
import { plugin } from './module';

describe('plugin', () => {
  it('registers the data source with its editors', () => {
    expect(plugin.DataSourceClass).toBe(ODataSource);
    expect(plugin.components.ConfigEditor).toBe(ConfigEditor);
    expect(plugin.components.QueryEditor).toBe(QueryEditor);
  });
});
