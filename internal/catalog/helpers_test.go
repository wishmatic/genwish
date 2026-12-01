package catalog

func relationsWithSynonyms() stubRelations {
	return stubRelations{
		byName:    map[string][]string{},
		synonyms:  map[string][]string{"piss": {"pee", "urine"}},
		canonical: map[string]string{"piss": "pee"},
	}
}
