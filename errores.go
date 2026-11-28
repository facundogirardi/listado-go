package main

// CATALOGO UNIFICADO DE ERRORES
//
// Cada error tiene un CODIGO fijo y un MENSAJE fijo. El mismo codigo
// aparece en errores.txt, en operaciones.csv, en el resumen del listado y en
// el log. Asi se pueden contar, filtrar en Excel o documentar en un manual
// ("E006 = fecha invalida") sin depender de como este redactado el texto.
//
//   E0xx  error de REGISTRO: se rechaza ese registro y el proceso sigue.
//         El programa termina igual con RC=0.
//   F0xx  error GRAVE de ARCHIVO: se rechaza el archivo entero, no se generan
//         salidas y el programa termina con RC=200.
//
// Para ver el catalogo:  go run . -catalogo

import (
	"fmt"
	"io"
	"sort"
)

// Errores de registro
const (
	CodLargoRegistro   = "E001"
	CodLegajoNoNum     = "E002"
	CodLegajoCero      = "E003"
	CodNombreVacio     = "E004"
	CodSucursalNoNum   = "E005"
	CodFechaInvalida   = "E006"
	CodImporteVacio    = "E007"
	CodImporteSinComa  = "E008"
	CodImporteEntero   = "E009"
	CodImporteDecimal  = "E010"
	CodImporteRango    = "E011"
	CodImporteNoPositi = "E012"
	CodTipoInvalido    = "E013"
	CodSecuencia       = "E014"
	CodCodificacion    = "E015"
	CodFechaFutura     = "E016"
)

// Errores de archivo (fatales)
const (
	CodArchivo         = "F001"
	CodArchivoVacio    = "F002"
	CodHeader          = "F003"
	CodFechaHeader     = "F004"
	CodFaltaTrailer    = "F005"
	CodTrailer         = "F006"
	CodCantidadTrailer = "F007"
	CodDespuesTrailer  = "F008"
	CodParametro       = "F009"
)

var catalogo = map[string]string{
	CodLargoRegistro:   "largo de registro incorrecto",
	CodLegajoNoNum:     "legajo no numerico",
	CodLegajoCero:      "legajo en cero",
	CodNombreVacio:     "nombre vacio",
	CodSucursalNoNum:   "sucursal no numerica",
	CodFechaInvalida:   "fecha invalida",
	CodImporteVacio:    "importe vacio",
	CodImporteSinComa:  "importe sin coma decimal",
	CodImporteEntero:   "importe con parte entera invalida",
	CodImporteDecimal:  "importe sin 2 decimales",
	CodImporteRango:    "importe fuera de rango",
	CodImporteNoPositi: "importe debe ser mayor a cero",
	CodTipoInvalido:    "tipo de movimiento invalido (se espera C o D)",
	CodSecuencia:       "registro fuera de secuencia por sucursal",
	CodCodificacion:    "caracteres invalidos para la codificacion indicada",
	CodFechaFutura:     "fecha posterior a la fecha de proceso",

	CodArchivo:         "error de lectura o grabacion de archivos",
	CodArchivoVacio:    "archivo de entrada vacio",
	CodHeader:          "falta el header o es invalido",
	CodFechaHeader:     "fecha de proceso del header invalida",
	CodFaltaTrailer:    "falta el trailer: archivo incompleto",
	CodTrailer:         "trailer invalido",
	CodCantidadTrailer: "la cantidad del trailer no coincide con lo leido",
	CodDespuesTrailer:  "hay registros despues del trailer",
	CodParametro:       "parametro invalido",
}

// ErrorValidacion es un error con codigo del catalogo.
// Implementa la interfaz error, asi que se puede devolver como cualquier error.
type ErrorValidacion struct {
	Codigo  string // "E006"
	Mensaje string // texto fijo del catalogo: "fecha invalida"
	Detalle string // dato concreto de este caso: "\"20261340\"" (opcional)
}

// nuevoError arma un error a partir de su codigo. El detalle se escribe
// como en fmt.Printf. Si el codigo no esta en el catalogo es un error de
// programacion y el programa se detiene (panic) para que se corrija.
func nuevoError(codigo string, formato string, args ...any) *ErrorValidacion {
	msg, ok := catalogo[codigo]
	if !ok {
		panic("codigo de error no catalogado: " + codigo)
	}
	return &ErrorValidacion{Codigo: codigo, Mensaje: msg, Detalle: fmt.Sprintf(formato, args...)}
}

// Texto devuelve mensaje + detalle, sin el codigo.
func (e *ErrorValidacion) Texto() string {
	if e.Detalle == "" {
		return e.Mensaje
	}
	return e.Mensaje + ": " + e.Detalle
}

// Error devuelve "CODIGO mensaje: detalle" (lo usa fmt al imprimir con %s / %v).
func (e *ErrorValidacion) Error() string {
	return e.Codigo + " " + e.Texto()
}

// conLinea devuelve una copia del error indicando el numero de linea.
func (e *ErrorValidacion) conLinea(n int) *ErrorValidacion {
	c := *e
	if c.Detalle == "" {
		c.Detalle = fmt.Sprintf("linea %d", n)
	} else {
		c.Detalle = fmt.Sprintf("linea %d, %s", n, c.Detalle)
	}
	return &c
}

// imprimirCatalogo lista todos los codigos ordenados.
func imprimirCatalogo(w io.Writer) {
	codigos := make([]string, 0, len(catalogo))
	for c := range catalogo {
		codigos = append(codigos, c)
	}
	sort.Strings(codigos)

	fmt.Fprintln(w, "CATALOGO DE ERRORES")
	fmt.Fprintln(w, "  E0xx = se rechaza el registro (RC=0)   F0xx = error grave, se rechaza el archivo (RC=200)")
	fmt.Fprintln(w)
	for _, c := range codigos {
		fmt.Fprintf(w, "  %s  %s\n", c, catalogo[c])
	}
}
