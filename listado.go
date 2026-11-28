package main

// Listado impreso de los movimientos ACEPTADOS, con cabecera, salto de hoja,
// corte de control por sucursal, total general y resumen de rechazos por
// codigo de error.

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const anchoListado = 80

// Listado arma un reporte impreso con control de hoja, al estilo COBOL /
// Natural: contador de lineas, contador de hojas y cabecera repetida.
type Listado struct {
	w              io.Writer
	lineasPorHoja  int
	linea          int // lineas ya usadas en la hoja actual
	hoja           int // numero de hoja actual
	fechaProceso   time.Time
	fechaEmision   time.Time
	enSucursal     bool // hay una sucursal "abierta" (para repetirla en la hoja nueva)
	sucursalActual int
}

// NuevoListado prepara el listado. fechaProceso viene del header del archivo.
func NuevoListado(w io.Writer, lineasPorHoja int, fechaProceso time.Time) *Listado {
	return &Listado{
		w:             w,
		lineasPorHoja: lineasPorHoja,
		// Truco clasico (MOVE 99 TO WS-LINEAS): arrancamos con la hoja
		// "llena" para que lo primero que se imprima dispare la cabecera.
		linea:        lineasPorHoja,
		fechaProceso: fechaProceso,
		fechaEmision: time.Now(),
	}
}

// escribir imprime una linea y suma al contador.
func (l *Listado) escribir(texto string) {
	fmt.Fprintln(l.w, texto)
	l.linea++
}

// controlarSalto verifica si entran "n" lineas mas en la hoja actual.
// Si no entran, salta de hoja. Pedir n > 1 sirve para no dejar, por
// ejemplo, un subtotal partido entre dos hojas.
func (l *Listado) controlarSalto(n int) {
	if l.linea+n > l.lineasPorHoja {
		l.cabecera()
	}
}

func (l *Listado) cabecera() {
	if l.hoja > 0 {
		// Form feed (salto de pagina). Es lo que genera un
		// WRITE ... AFTER ADVANCING PAGE o un EJECT / NEWPAGE en Natural.
		fmt.Fprint(l.w, "\f")
	}
	l.hoja++
	l.linea = 0

	guiones := strings.Repeat("-", anchoListado)
	l.escribir(fmt.Sprintf("%-30s%-40s%s", "EMPRESA DEMO S.A.", "LISTADO DE MOVIMIENTOS ACEPTADOS", fmt.Sprintf("HOJA: %4d", l.hoja)))
	l.escribir(fmt.Sprintf("%-34s%46s", "PROGRAMA: LISTADO",
		fmt.Sprintf("PROCESO: %s  EMITIDO: %s", l.fechaProceso.Format("02/01/2006"), l.fechaEmision.Format("02/01/2006 15:04"))))
	l.escribir(guiones)
	l.escribir(fmt.Sprintf("%-6s  %-30s  %-10s  %-12s %15s", "LEGAJO", "NOMBRE", "FECHA", "TIPO", "IMPORTE"))
	l.escribir(guiones)

	if l.enSucursal {
		l.escribir(fmt.Sprintf("SUCURSAL: %03d (continuacion)", l.sucursalActual))
	}
}

// InicioSucursal imprime el titulo del grupo (corte de control).
func (l *Listado) InicioSucursal(sucursal int) {
	l.controlarSalto(3) // titulo + al menos un detalle + linea en blanco
	if l.linea > 5 {    // si no estamos recien empezando la hoja, dejamos un renglon
		l.escribir("")
	}
	l.escribir(fmt.Sprintf("SUCURSAL: %03d", sucursal))
	l.enSucursal = true
	l.sucursalActual = sucursal
}

func (l *Listado) Detalle(r Registro) {
	l.controlarSalto(1)
	l.escribir(fmt.Sprintf("%06d  %-30.30s  %s  %-12s %15s",
		r.Legajo,
		r.Nombre,
		r.Fecha.Format("02/01/2006"),
		r.DescripcionTipo(),
		r.ImporteConSigno().Editado(),
	))
}

func (l *Listado) TotalSucursal(sucursal, cantidad int, total Importe) {
	l.controlarSalto(2)
	l.escribir(fmt.Sprintf("%64s %15s", "", strings.Repeat("-", 15)))
	l.escribir(fmt.Sprintf("%64s %15s",
		fmt.Sprintf("TOTAL SUCURSAL %03d (%d movs.)", sucursal, cantidad),
		total.Editado()))
	l.enSucursal = false
}

// Estadisticas son los contadores y acumuladores de todo el proceso.
type Estadisticas struct {
	Leidos, Aceptados, Rechazados int
	TotalGeneral                  Importe        // suma de los aceptados (con signo)
	RechazosPorCodigo             map[string]int // cuantas veces aparecio cada codigo de error
}

func (l *Listado) TotalGeneral(e Estadisticas) {
	l.controlarSalto(7)
	l.escribir("")
	l.escribir(strings.Repeat("=", anchoListado))
	l.escribir(fmt.Sprintf("%64s %15s", fmt.Sprintf("TOTAL GENERAL ACEPTADOS (%d movs.)", e.Aceptados), e.TotalGeneral.Editado()))
	l.escribir(strings.Repeat("=", anchoListado))
	l.escribir(fmt.Sprintf("REGISTROS LEIDOS    : %6d", e.Leidos))
	l.escribir(fmt.Sprintf("REGISTROS ACEPTADOS : %6d", e.Aceptados))
	l.escribir(fmt.Sprintf("REGISTROS RECHAZADOS: %6d", e.Rechazados))

	if len(e.RechazosPorCodigo) == 0 {
		return
	}

	// Resumen de rechazos ordenado por codigo. Un registro con varios
	// errores suma en cada uno de sus codigos.
	codigos := make([]string, 0, len(e.RechazosPorCodigo))
	for c := range e.RechazosPorCodigo {
		codigos = append(codigos, c)
	}
	sort.Strings(codigos)

	// Pedimos lugar para la tabla completa, asi no queda partida entre hojas.
	l.controlarSalto(3 + len(codigos))
	l.escribir("")
	l.escribir("RESUMEN DE ERRORES POR CODIGO (detalle en errores.txt / operaciones.csv)")
	l.escribir(fmt.Sprintf("  %-6s %-62s %8s", "CODIGO", "DESCRIPCION", "CANTIDAD"))
	for _, c := range codigos {
		l.controlarSalto(1)
		l.escribir(fmt.Sprintf("  %-6s %-62.62s %8d", c, catalogo[c], e.RechazosPorCodigo[c]))
	}
}
