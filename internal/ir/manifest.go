package ir

import (
	"encoding/json"
)

type rootManifest struct {
	SchemaVersion       string             `json:"$schema_version"`
	System              *SystemMeta        `json:"system"`
	ValidationSchemaURL string             `json:"validation_schema_url,omitempty"`
	Resources           []resourceManifest `json:"resources"`
}

type auditManifest struct {
	CreatedBy string `json:"created_by,omitempty"`
	UpdatedBy string `json:"updated_by,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type resourceManifest struct {
	Name             string             `json:"name"`
	PluralName       string             `json:"plural_name"`
	Title            *Localized         `json:"title"`
	Icon             string             `json:"icon"`
	APIPath          string             `json:"api_path"`
	DisplayInSidebar *bool              `json:"display_in_sidebar,omitempty"`
	Group            *Localized         `json:"group,omitempty"`
	Order            *int               `json:"order,omitempty"`
	DefaultSort      string             `json:"default_sort,omitempty"`
	PerPageDefault   int                `json:"per_page_default,omitempty"`
	SearchableFields []string           `json:"searchable_fields,omitempty"`
	SortableFields   []string           `json:"sortable_fields,omitempty"`
	FilterableFields []string           `json:"filterable_fields,omitempty"`
	ConcurrencyField string             `json:"concurrency_field,omitempty"`
	AuditFields      *auditManifest     `json:"audit_fields,omitempty"`
	Permissions      *PermissionsConfig `json:"permissions,omitempty"`
	Fields           []fieldManifest    `json:"fields"`
}

type relationManifest struct {
	Resource      string `json:"resource"`
	Cardinality   string `json:"cardinality"`
	ValueField    string `json:"value_field"`
	LabelField    string `json:"label_field"`
	DisplayKey    string `json:"display_key,omitempty"`
	FetchEndpoint string `json:"fetch_endpoint"`
	SearchParam   string `json:"search_param,omitempty"`
	DebounceMS    *int   `json:"debounce_ms,omitempty"`
	PerPage       *int   `json:"per_page,omitempty"`
}

type validationManifest struct {
	MinLength     *int       `json:"min_length,omitempty"`
	MaxLength     *int       `json:"max_length,omitempty"`
	Min           *float64   `json:"min,omitempty"`
	Max           *float64   `json:"max,omitempty"`
	Pattern       string     `json:"pattern,omitempty"`
	Unique        bool       `json:"unique,omitempty"`
	MinDate       string     `json:"min_date,omitempty"`
	MaxDate       *string    `json:"max_date,omitempty"`
	CustomMessage *Localized `json:"custom_message,omitempty"`
}

type fieldManifest struct {
	Name          string              `json:"name"`
	Label         *Localized          `json:"label"`
	Type          string              `json:"type"`
	FormType      string              `json:"form_type"`
	Calendar      string              `json:"calendar,omitempty"`
	PrimaryKey    bool                `json:"primary_key,omitempty"`
	Nullable      bool                `json:"nullable,omitempty"`
	DisplayAs     string              `json:"display_as,omitempty"`
	ColWidth      *int                `json:"col_width,omitempty"`
	Order         *int                `json:"order,omitempty"`
	Required      bool                `json:"required,omitempty"`
	ReadOnly      bool                `json:"readonly,omitempty"`
	HiddenInTable bool                `json:"hidden_in_table,omitempty"`
	HiddenInForm  bool                `json:"hidden_in_form,omitempty"`
	Accordion     bool                `json:"accordion,omitempty"`
	Rows          *int                `json:"rows,omitempty"`
	Options       []*OptionItem       `json:"options,omitempty"`
	DefaultValue  any                 `json:"default_value,omitempty"`
	DependsOn     *DependsOn          `json:"depends_on,omitempty"`
	Validation    *validationManifest `json:"validation,omitempty"`
	Relation      *relationManifest   `json:"relation,omitempty"`
	UploadConfig  *Upload             `json:"upload_config,omitempty"`
}

func renderManifestJSON(prog *Program) ([]byte, error) {
	resources := make([]resourceManifest, 0, len(prog.Resources))
	for _, res := range prog.Resources {
		sidebar := res.DisplayInSidebar
		perms := res.Permissions

		rm := resourceManifest{
			Name:             res.Name,
			PluralName:       res.Plural,
			Title:            res.Title,
			Icon:             res.Icon,
			APIPath:          res.APIPath,
			DisplayInSidebar: &sidebar,
			Group:            res.Group,
			Order:            res.Order,
			DefaultSort:      res.DefaultSort,
			PerPageDefault:   res.PerPage,
			SearchableFields: res.Searchable,
			SortableFields:   res.Sortable,
			FilterableFields: res.Filterable,
			Permissions:      &perms,
			Fields:           make([]fieldManifest, 0, len(res.Fields)),
		}
		if res.ConcurrencyField != nil {
			rm.ConcurrencyField = res.ConcurrencyField.Name
		}
		if res.Audit.HasAny() {
			am := &auditManifest{}
			if res.Audit.CreatedBy != nil {
				am.CreatedBy = res.Audit.CreatedBy.Name
			}
			if res.Audit.UpdatedBy != nil {
				am.UpdatedBy = res.Audit.UpdatedBy.Name
			}
			if res.Audit.CreatedAt != nil {
				am.CreatedAt = res.Audit.CreatedAt.Name
			}
			if res.Audit.UpdatedAt != nil {
				am.UpdatedAt = res.Audit.UpdatedAt.Name
			}
			rm.AuditFields = am
		}

		for _, f := range res.Fields {
			fm := fieldManifest{
				Name:          f.Name,
				Label:         f.Label,
				Type:          f.Type,
				FormType:      f.Form,
				Calendar:      f.Calendar,
				PrimaryKey:    f.PrimaryKey,
				Nullable:      f.Nullable,
				DisplayAs:     f.Display,
				ColWidth:      f.ColWidth,
				Order:         f.Order,
				Required:      f.Required,
				ReadOnly:      f.ReadOnly,
				HiddenInTable: f.HiddenInTable,
				HiddenInForm:  f.HiddenInForm,
				Accordion:     f.Accordion,
				Rows:          f.Rows,
				Options:       f.Options,
				DependsOn:     f.DependsOn,
				UploadConfig:  f.Upload,
			}
			if f.Default != nil {
				fm.DefaultValue = literalValue(f.Default)
			}
			if f.Validation != nil {
				fm.Validation = &validationManifest{
					MinLength:     f.Validation.MinLength,
					MaxLength:     f.Validation.MaxLength,
					Min:           f.Validation.Min,
					Max:           f.Validation.Max,
					Pattern:       f.Validation.Pattern,
					Unique:        f.Validation.Unique,
					MinDate:       f.Validation.MinDate,
					MaxDate:       f.Validation.MaxDate,
					CustomMessage: f.Validation.CustomMessage,
				}
			}
			if f.Relation != nil {
				fm.Relation = &relationManifest{
					Resource:      f.Relation.TargetName,
					Cardinality:   f.Relation.Cardinality,
					ValueField:    f.Relation.ValueFieldName,
					LabelField:    f.Relation.LabelFieldName,
					DisplayKey:    f.Relation.DisplayKey,
					FetchEndpoint: f.Relation.FetchEndpoint,
					SearchParam:   f.Relation.SearchParam,
					DebounceMS:    f.Relation.DebounceMS,
					PerPage:       f.Relation.PerPage,
				}
			}
			rm.Fields = append(rm.Fields, fm)
		}
		resources = append(resources, rm)
	}

	root := rootManifest{
		SchemaVersion:       "1.6.0",
		System:              prog.System,
		ValidationSchemaURL: prog.ValidationSchemaURL,
		Resources:           resources,
	}
	return json.MarshalIndent(root, "", "  ")
}
