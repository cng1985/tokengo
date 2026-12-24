package gateway

func simple(u User) AccountSimple {
	return AccountSimple{u.ID, u.Email, u.Admin, u.Disabled, u.CreatedAt}
}
func modelSimple(m Model) ModelSimple {
	return ModelSimple{m.ID, m.UserID, m.Alias, m.Provider, m.Name, m.CreatedAt}
}
