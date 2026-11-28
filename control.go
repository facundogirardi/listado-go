package main

// Registros de control: HEADER (primer registro) y TRAILER (ultimo registro).
//
// Sirven para detectar archivos incompletos o equivocados. Por ejemplo, si
// la transferencia se corto a la mitad, falta el trailer. Si la cantidad del
// trailer no coincide con lo leido, se perdieron o sobran registros.
// En esos casos se rechaza el ARCHIVO COMPLETO (errores F0xx, RC=200).
//
// ---------------------------------------------------------------------
// LAYOUT HEADER (60 posiciones)
//   01-03  3  Tipo de registro   "HDR"
//   04-11  8  Fecha de proceso   AAAAMMDD
//   12-60 49  Filler             espacios
//
// LAYOUT TRAILER (60 posiciones)
//   01-03  3  Tipo de registro   "TRL"
//   04-12  9  Cantidad           cantidad de registros de detalle (sin HDR/TRL)
//   13-60 48  Filler             espacios
// ---------------------------------------------------------------------

import (
	"strconv"
	"strings"
	"time"
)

const (
	prefijoHeader  = "HDR"
	prefijoTrailer = "TRL"
)

var (
	campoTipoRegistro = Campo{Desde: 1, Largo: 3}
	campoHdrFecha     = Campo{Desde: 4, Largo: 8}
	campoTrlCantidad  = Campo{Desde: 4, Largo: 9}
)

type Header struct {
	FechaProceso time.Time
}

type Trailer struct {
	Cantidad int
}

// ParsearHeader valida que la linea sea un header correcto.
func ParsearHeader(linea string) (Header, *ErrorValidacion) {
	r := []rune(linea)
	if len(r) != LargoRegistro || campoTipoRegistro.De(r) != prefijoHeader {
		return Header{}, nuevoError(CodHeader, "se esperaba %s... de %d posiciones", prefijoHeader, LargoRegistro)
	}
	f, err := time.Parse("20060102", campoHdrFecha.De(r))
	if err != nil {
		return Header{}, nuevoError(CodFechaHeader, "%q", campoHdrFecha.De(r))
	}
	return Header{FechaProceso: f}, nil
}

// EsTrailer indica si la linea es (o pretende ser) el trailer.
func EsTrailer(linea string) bool {
	return strings.HasPrefix(linea, prefijoTrailer)
}

// ParsearTrailer valida el trailer y devuelve la cantidad informada.
func ParsearTrailer(linea string) (Trailer, *ErrorValidacion) {
	r := []rune(linea)
	if len(r) != LargoRegistro {
		return Trailer{}, nuevoError(CodTrailer, "largo %d, se esperaba %d", len(r), LargoRegistro)
	}
	cant := campoTrlCantidad.De(r)
	if !esNumerico(cant) {
		return Trailer{}, nuevoError(CodTrailer, "cantidad no numerica %q", cant)
	}
	n, _ := strconv.Atoi(cant)
	return Trailer{Cantidad: n}, nil
}
