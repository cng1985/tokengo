package response

type Response[T any] struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data T      `json:"data,omitempty"`
}
type PageResponse[T any] struct {
	Code     int    `json:"code"`
	Msg      string `json:"msg"`
	Data     []T    `json:"data"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

func OK[T any](v T) Response[T] { return Response[T]{Msg: "ok", Data: v} }
