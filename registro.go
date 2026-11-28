package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------
// LAYOUT DEL REGISTRO DE DETALLE (ancho fijo, 60 posiciones)
//
//   Pos.   Largo  Campo      Formato
//   01-06    6    Legajo     numerico
//   07-36   30    Nombre     alfanumerico
//   37-39    3    Sucursal   numerico
//   40-47    8    Fecha      AAAAMMDD
//   48-59   12    Importe    con coma decimal, alineado a derecha ("    1500,00")
//   60-60    1    Tipo       C = cobro / D = devolucion
//
// El archivo completo es:  HEADER + detalles + TRAILER  (ver control.go)
// ---------------------------------------------------------------------

const LargoRegistro = 60

// Campo describe una posicion dentro del registro, igual que en un
// layout de COBOL: posicion inicial (empezando en 1) y largo.
type Campo struct {
	Desde int
	Largo int
}

// De "recorta" el campo de la linea (como una REDEFINES / MOVE de substring).
// Trabaja con runas (caracteres) y no con bytes, para que una Ñ en UTF-8
// (que ocupa 2 bytes) cuente como 1 posicion.
func (c Campo) De(linea []rune) string {
	return string(linea[c.Desde-1 : c.Desde-1+c.Largo])
}

var (
	campoLegajo   = Campo{Desde: 1, Largo: 6}
	campoNombre   = Campo{Desde: 7, Largo: 30}
	campoSucursal = Campo{Desde: 37, Largo: 3}
	campoFecha    = Campo{Desde: 40, Largo: 8}
	campoImporte  = Campo{Desde: 48, Largo: 12}
	campoTipo     = Campo{Desde: 60, Largo: 1}
)

// Registro es el registro ya convertido a tipos de Go.
type Registro struct {
	Legajo   int
	Nombre   string
	Sucursal int
	Fecha    time.Time
	Importe  Importe
	Tipo     byte
}

// ParsearRegistro separa los campos de la linea y valida cada uno.
// Devuelve TODOS los errores encontrados (no corta en el primero),
// asi el archivo de rechazos es mas util. Cada error tiene su codigo
// del catalogo (errores.go).
func ParsearRegistro(linea string) (Registro, []*ErrorValidacion) {
	var r Registro
	var errores []*ErrorValidacion
	runas := []rune(linea)

	// 1) Validacion de estructura: si el largo no es correcto no podemos
	//    confiar en ninguna posicion, asi que cortamos aca.
	if len(runas) != LargoRegistro {
		return r, []*ErrorValidacion{
			nuevoError(CodLargoRegistro, "largo %d, se esperaba %d", len(runas), LargoRegistro),
		}
	}

	// 2) Validaciones de formato, campo por campo.
	legajo := campoLegajo.De(runas)
	if !esNumerico(legajo) {
		errores = append(errores, nuevoError(CodLegajoNoNum, "%q", legajo))
	} else {
		r.Legajo, _ = strconv.Atoi(legajo)
		if r.Legajo == 0 {
			errores = append(errores, nuevoError(CodLegajoCero, ""))
		}
	}

	r.Nombre = strings.TrimSpace(campoNombre.De(runas))
	if r.Nombre == "" {
		errores = append(errores, nuevoError(CodNombreVacio, ""))
	}

	sucursal := campoSucursal.De(runas)
	if !esNumerico(sucursal) {
		errores = append(errores, nuevoError(CodSucursalNoNum, "%q", sucursal))
	} else {
		r.Sucursal, _ = strconv.Atoi(sucursal)
	}

	fecha := campoFecha.De(runas)
	if f, err := time.Parse("20060102", fecha); err != nil {
		errores = append(errores, nuevoError(CodFechaInvalida, "%q", fecha))
	} else {
		r.Fecha = f
	}

	if imp, e := ParsearImporte(campoImporte.De(runas)); e != nil {
		errores = append(errores, e)
	} else if imp <= 0 {
		// 3) Validacion de negocio: el formato es correcto, pero la regla
		//    dice que el importe siempre viene positivo (el signo lo da el tipo).
		errores = append(errores, nuevoError(CodImporteNoPositi, "%s", imp.Editado()))
	} else {
		r.Importe = imp
	}

	tipo := campoTipo.De(runas)
	if tipo != "C" && tipo != "D" {
		errores = append(errores, nuevoError(CodTipoInvalido, "%q", tipo))
	} else {
		r.Tipo = tipo[0]
	}

	return r, errores
}

// CamposCrudos devuelve los 6 campos tal como vienen en la linea (sin
// espacios a los costados). Se usa para mostrar los registros rechazados
// en el CSV. Si el largo es incorrecto no se puede cortar: devuelve vacios.
func CamposCrudos(linea string) []string {
	campos := []Campo{campoLegajo, campoNombre, campoSucursal, campoFecha, campoTipo, campoImporte}
	res := make([]string, len(campos))
	runas := []rune(linea)
	if len(runas) != LargoRegistro {
		return res
	}
	for i, c := range campos {
		res[i] = strings.TrimSpace(c.De(runas))
	}
	return res
}

// ImporteConSigno: las devoluciones (D) restan.
func (r Registro) ImporteConSigno() Importe {
	if r.Tipo == 'D' {
		return -r.Importe
	}
	return r.Importe
}

func (r Registro) DescripcionTipo() string {
	if r.Tipo == 'D' {
		return "DEVOLUCION"
	}
	return "COBRO"
}

// ---------------------------------------------------------------------
// LAYOUT DEL ARCHIVO DE SALIDA "aceptados.txt" (ancho fijo, 62 posiciones)
//
//   01-06    6    Legajo     ceros a la izquierda
//   07-36   30    Nombre     espacios a la derecha
//   37-39    3    Sucursal   ceros a la izquierda
//   40-47    8    Fecha      AAAAMMDD
//   48-61   14    Importe    con signo y decimal implicito: +0000000150000 = 1500,00
//   62-62    1    Tipo
// ---------------------------------------------------------------------

func (r Registro) FormatoSalida() string {
	return fmt.Sprintf("%06d%-30.30s%03d%s%+014d%c",
		r.Legajo,
		r.Nombre,
		r.Sucursal,
		r.Fecha.Format("20060102"),
		int64(r.Importe),
		r.Tipo,
	)
}
