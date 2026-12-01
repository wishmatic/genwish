package credential

type stubStore struct {
	key       string
	loadErr   error
	saveErr   error
	deleteErr error
	deleted   bool
}

func (s *stubStore) Load() (string, error) {
	if s.loadErr != nil {
		return "", s.loadErr
	}

	if s.key == "" {
		return "", ErrNotFound
	}

	return s.key, nil
}

func (s *stubStore) Save(key string) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	s.key = key

	return nil
}

func (s *stubStore) Delete() error {
	s.deleted = true

	if s.deleteErr != nil {
		return s.deleteErr
	}

	s.key = ""

	return nil
}
