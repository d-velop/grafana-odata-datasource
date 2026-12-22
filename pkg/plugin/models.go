package plugin

const formatLogs = "Logs"

const formatCount = "Count"

const logLevelFieldName = "level"

type queryModel struct {
	EntitySet        entitySet         `json:"entitySet"`
	TimeProperty     *property         `json:"timeProperty"`
	Properties       []property        `json:"properties"`
	FilterConditions []filterCondition `json:"filterConditions"`
	Format           string            `json:"format"`
	LogLineProperty  *property         `json:"logLineProperty"`
	LogLevelProperty *property         `json:"logLevelProperty"`
	SeriesProperties []property        `json:"seriesProperties"`
	RowLimit         int               `json:"rowLimit"`
}

type schema struct {
	EntityTypes map[string]entityType `json:"entityTypes"`
	EntitySets  map[string]entitySet  `json:"entitySets"`
}

type entityType struct {
	Name          string     `json:"name"`
	QualifiedName string     `json:"qualifiedName"`
	Properties    []property `json:"properties"`
}

type entitySet struct {
	Name       string `json:"name"`
	EntityType string `json:"entityType"`
}

type property struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type filterCondition struct {
	Property property `json:"property"`
	Operator string   `json:"operator"`
	Value    string   `json:"value"`
	Values   []string `json:"values"`
}
