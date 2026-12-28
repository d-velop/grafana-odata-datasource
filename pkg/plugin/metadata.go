package plugin

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
)

func readEdmx(resp *http.Response, err error) (odata.Edmx, error) {
	if err != nil {
		return odata.Edmx{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return odata.Edmx{}, unexpectedStatus(resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return odata.Edmx{}, err
	}
	var edmx odata.Edmx
	if err := xml.Unmarshal(body, &edmx); err != nil {
		return odata.Edmx{}, fmt.Errorf("the service did not return its metadata as XML: %w", err)
	}
	return edmx, nil
}

func keyPropertiesByEntitySet(edmx odata.Edmx) map[string][]string {
	keysOfType := map[string][]string{}
	for _, dataServices := range edmx.DataServices {
		for _, s := range dataServices.Schemas {
			for _, et := range s.EntityTypes {
				var names []string
				for _, key := range et.Key {
					for _, ref := range key.PropertyRef {
						names = append(names, ref.Name)
					}
				}
				keysOfType[s.Namespace+"."+et.Name] = names
			}
		}
	}
	keys := map[string][]string{}
	for _, dataServices := range edmx.DataServices {
		for _, s := range dataServices.Schemas {
			for _, container := range s.EntityContainers {
				for _, set := range container.EntitySet {
					keys[set.Name] = keysOfType[set.EntityType]
				}
			}
		}
	}
	return keys
}
