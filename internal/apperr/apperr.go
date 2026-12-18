// Package apperr define os erros que atravessam as camadas e viram status HTTP no handler.
package apperr

import (
	"errors"
	"fmt"
)

// ErrNotFound indica que o recurso pedido não existe (HTTP 404).
var ErrNotFound = errors.New("não encontrado")

// ValidationError é dado inválido vindo do cliente (HTTP 400). A mensagem vai para a resposta.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Invalid cria um ValidationError com mensagem formatada.
func Invalid(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// UpstreamError é falha de um serviço externo (HTTP 502). Msg vai para a resposta; Err só para o log.
type UpstreamError struct {
	Msg string
	Err error
}

func (e *UpstreamError) Error() string { return e.Msg + ": " + e.Err.Error() }
func (e *UpstreamError) Unwrap() error { return e.Err }
