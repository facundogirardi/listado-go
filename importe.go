package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Importe guarda el valor en CENTAVOS dentro de un entero.
//
// Es el equivalente a un PIC S9(11)V99 de COBOL o un N11.2 de Natural:
// el decimal es "implicito". Nunca usamos float64 para dinero porque
// 0.1 + 0.2 != 0.3 en punto flotante.
type Importe int64

// ParsearImporte convierte un texto con coma decimal ("1234,56", "-50,00",
// "   0,99") a centavos. Exige exactamente 2 decimales y no acepta
// separador de miles. Los errores salen del catalogo (E007 a E011).
func ParsearImporte(texto string) (Importe, *ErrorValidacion) {
	s := strings.TrimSpace(texto)
	if s == "" {
		return 0, nuevoError(CodImporteVacio, "")
	}

	negativo := false
	switch s[0] {
	case '-':
		negativo = true
		s = s[1:]
	case '+':
		s = s[1:]
	}

	entero, decimales, tieneComa := strings.Cut(s, ",")
	if !tieneComa {
		return 0, nuevoError(CodImporteSinComa, "%q", texto)
	}
	if !esNumerico(entero) {
		return 0, nuevoError(CodImporteEntero, "%q", texto)
	}
	if len(decimales) != 2 || !esNumerico(decimales) {
		return 0, nuevoError(CodImporteDecimal, "%q", texto)
	}

	e, err := strconv.ParseInt(entero, 10, 64)
	if err != nil {
		return 0, nuevoError(CodImporteRango, "%q", texto)
	}
	d, _ := strconv.ParseInt(decimales, 10, 64)

	valor := Importe(e*100 + d)
	if negativo {
		valor = -valor
	}
	return valor, nil
}

// Editado devuelve el importe "editado" para el listado, con punto de
// miles y coma decimal: -1.234.567,89 (como una mascara ZZZ.ZZZ.ZZ9,99-).
func (i Importe) Editado() string {
	negativo := i < 0
	if negativo {
		i = -i
	}
	entero := strconv.FormatInt(int64(i)/100, 10)
	centavos := int64(i) % 100

	var b strings.Builder
	for k, c := range entero {
		if k > 0 && (len(entero)-k)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}

	res := fmt.Sprintf("%s,%02d", b.String(), centavos)
	if negativo {
		res = "-" + res
	}
	return res
}

// Plano devuelve el importe con coma decimal y SIN punto de miles:
// -1234567,89. Es el formato del CSV, porque Excel en castellano lo toma
// directamente como numero.
func (i Importe) Plano() string {
	signo := ""
	if i < 0 {
		signo = "-"
		i = -i
	}
	return fmt.Sprintf("%s%d,%02d", signo, int64(i)/100, int64(i)%100)
}

// esNumerico indica si el texto no esta vacio y tiene solo digitos 0-9
// (equivale a "IF CAMPO IS NUMERIC" en COBOL).
func esNumerico(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
