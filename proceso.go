package main

// El proceso se hace en TRES ETAPAS:
//
//   1. LEER     (leerEntrada)  Lee el archivo completo: valida el header,
//               junta los detalles en memoria y controla el trailer.
//               Si algo esta mal se rechaza el archivo (F0xx) ANTES de
//               generar ninguna salida.
//
//   2. VALIDAR  (validar)      Valida cada detalle y le asigna sus errores.
//               Rechaza los movimientos con fecha posterior a la fecha de
//               proceso (E016). Si NO se ordena, controla la secuencia por sucursal
//               (E014). Despues separa los aceptados y, si se pidio, los
//               ordena por sucursal (aceptadosEnOrden).
//
//   3. GRABAR   (procesar)     Graba las cuatro salidas:
//               - errores.txt y operaciones.csv en el orden ORIGINAL del
//                 archivo, asi el numero de linea se puede ubicar facil.
//               - listado.txt y aceptados.txt en el orden por sucursal, que
//                 es el que necesita el corte de control.
//
// Por que se lee todo antes de procesar: para poder ordenar hace falta tener
// todos los registros. Con miles o cientos de miles de registros no es
// problema de memoria. Para archivos de varios GB conviene ordenarlos antes
// con un sort externo y usar -ordenar=false.

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// lineaLeida es un registro de detalle tal como se leyo del archivo.
type lineaLeida struct {
	nro         int    // numero de linea en el archivo original
	texto       string // contenido de la linea
	codInvalida bool   // la linea tenia caracteres invalidos para la codificacion
}

// resultado es un detalle ya validado.
type resultado struct {
	nro     int
	texto   string
	reg     Registro           // campos convertidos (validos solo si no hay errores)
	errores []*ErrorValidacion // vacio = aceptado
}

func (r *resultado) aceptado() bool { return len(r.errores) == 0 }

// =====================================================================
// ETAPA 1: LEER
// =====================================================================

// leerEntrada lee el archivo completo y controla header y trailer.
// Devuelve el header y los detalles en el orden del archivo.
func leerEntrada(ruta string, cod Codificacion) (Header, []lineaLeida, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return Header{}, nil, nuevoError(CodArchivo, "%v", err)
	}
	defer f.Close()

	lector := NuevoLector(f, cod)

	// ----- Header: tiene que ser el primer registro -----
	linea, errL := lector.Leer()
	if errors.Is(errL, io.EOF) {
		return Header{}, nil, nuevoError(CodArchivoVacio, "%s", ruta)
	}
	if errL != nil && !errors.Is(errL, errCodificacion) {
		return Header{}, nil, nuevoError(CodArchivo, "%v", errL)
	}
	header, eh := ParsearHeader(linea)
	if eh != nil {
		return Header{}, nil, eh.conLinea(lector.NroLinea)
	}
	log.Printf("HEADER fecha de proceso %s", header.FechaProceso.Format("02/01/2006"))

	// ----- Detalles hasta el trailer -----
	var detalles []lineaLeida
	var trailer *Trailer
	for {
		linea, errL := lector.Leer()
		if errors.Is(errL, io.EOF) {
			break
		}
		if errL != nil && !errors.Is(errL, errCodificacion) {
			return Header{}, nil, nuevoError(CodArchivo, "%v", errL)
		}
		if strings.TrimSpace(linea) == "" {
			continue // las lineas en blanco se ignoran
		}
		if trailer != nil {
			return Header{}, nil, nuevoError(CodDespuesTrailer, "linea %d", lector.NroLinea)
		}
		if EsTrailer(linea) {
			t, et := ParsearTrailer(linea)
			if et != nil {
				return Header{}, nil, et.conLinea(lector.NroLinea)
			}
			trailer = &t
			continue
		}
		detalles = append(detalles, lineaLeida{
			nro:         lector.NroLinea,
			texto:       linea,
			codInvalida: errL != nil,
		})
	}

	// ----- Trailer: control de integridad -----
	if trailer == nil {
		return Header{}, nil, nuevoError(CodFaltaTrailer, "")
	}
	if trailer.Cantidad != len(detalles) {
		return Header{}, nil, nuevoError(CodCantidadTrailer, "el trailer informa %d y se leyeron %d", trailer.Cantidad, len(detalles))
	}
	log.Printf("TRAILER control OK: %d registros", trailer.Cantidad)

	return header, detalles, nil
}

// =====================================================================
// ETAPA 2: VALIDAR Y ORDENAR
// =====================================================================

// validar valida cada detalle:
//   - formato y reglas del registro (ParsearRegistro),
//   - que la fecha del movimiento no sea posterior a fechaProceso (E016),
//   - si ordenar es false, que los aceptados vengan ordenados por sucursal (E014).
func validar(detalles []lineaLeida, ordenar bool, fechaProceso time.Time) []*resultado {
	resultados := make([]*resultado, len(detalles))
	for i, d := range detalles {
		r := &resultado{nro: d.nro, texto: d.texto}
		if d.codInvalida {
			r.errores = []*ErrorValidacion{nuevoError(CodCodificacion, "")}
		} else {
			r.reg, r.errores = ParsearRegistro(d.texto)

			// Regla de negocio: no se aceptan movimientos futuros. Solo se
			// controla si la fecha tiene formato valido (si no, ya tiene E006).
			if !r.reg.Fecha.IsZero() && r.reg.Fecha.After(fechaProceso) {
				r.errores = append(r.errores, nuevoError(CodFechaFutura, "movimiento %s, proceso %s",
					r.reg.Fecha.Format("02/01/2006"), fechaProceso.Format("02/01/2006")))
			}
		}
		resultados[i] = r
	}

	if !ordenar {
		// Control de secuencia: cada aceptado se compara con el ultimo
		// aceptado. Si su sucursal es menor, esta fuera de orden.
		hayAnterior, sucAnterior := false, 0
		for _, r := range resultados {
			if !r.aceptado() {
				continue
			}
			if hayAnterior && r.reg.Sucursal < sucAnterior {
				r.errores = append(r.errores, nuevoError(CodSecuencia, "sucursal %03d despues de %03d", r.reg.Sucursal, sucAnterior))
				continue
			}
			hayAnterior, sucAnterior = true, r.reg.Sucursal
		}
	}
	return resultados
}

// aceptadosEnOrden devuelve solo los aceptados. Si ordenar es true los
// ordena por sucursal con un orden ESTABLE: dentro de cada sucursal se
// respeta el orden en que venian en el archivo.
func aceptadosEnOrden(resultados []*resultado, ordenar bool) []*resultado {
	var aceptados []*resultado
	for _, r := range resultados {
		if r.aceptado() {
			aceptados = append(aceptados, r)
		}
	}
	if ordenar {
		sort.SliceStable(aceptados, func(i, j int) bool {
			return aceptados[i].reg.Sucursal < aceptados[j].reg.Sucursal
		})
	}
	return aceptados
}

// =====================================================================
// ETAPA 3: GRABAR LAS SALIDAS
// =====================================================================

// procesar ejecuta las tres etapas. Devuelve las estadisticas o un error
// grave (F0xx). Si devuelve error no queda ninguna salida nueva: los
// archivos se graban como .tmp y se borran si algo falla.
//
// fechaProceso es la fecha recibida por el parametro obligatorio -fecha:
// se imprime en el listado y los movimientos posteriores se rechazan (E016).
func procesar(rutaEntrada, dirSalida string, lineasPorHoja int, cod Codificacion, ordenar bool, fechaProceso time.Time) (est Estadisticas, err error) {
	est.RechazosPorCodigo = map[string]int{}

	// ----- Etapa 1 -----
	header, detalles, err := leerEntrada(rutaEntrada, cod)
	if err != nil {
		return est, err
	}
	est.Leidos = len(detalles)

	log.Printf("FECHA DE PROCESO %s (parametro -fecha); fecha del header %s",
		fechaProceso.Format("02/01/2006"), header.FechaProceso.Format("02/01/2006"))

	// ----- Etapa 2 -----
	resultados := validar(detalles, ordenar, fechaProceso)
	aceptados := aceptadosEnOrden(resultados, ordenar)
	if ordenar {
		log.Printf("ORDEN aceptados ordenados por sucursal")
	}

	// ----- Etapa 3: crear salidas (temporales) -----
	if e := os.MkdirAll(dirSalida, 0o755); e != nil {
		return est, nuevoError(CodArchivo, "%v", e)
	}
	var salidas []*ArchivoSalida
	defer func() {
		if err != nil {
			for _, s := range salidas {
				s.Descartar()
			}
		}
	}()
	for _, nombre := range []string{"listado.txt", "aceptados.txt", "errores.txt", "operaciones.csv"} {
		s, e := CrearSalida(filepath.Join(dirSalida, nombre))
		if e != nil {
			return est, nuevoError(CodArchivo, "%v", e)
		}
		salidas = append(salidas, s)
	}
	salListado, salAceptados, salErrores, salCSV := salidas[0], salidas[1], salidas[2], salidas[3]

	// ----- errores.txt y operaciones.csv (orden original) -----
	// CSV con separador ";" (la coma ya se usa como decimal), en UTF-8 con
	// BOM para que Excel muestre bien la Ñ y las tildes.
	salCSV.Write([]byte{0xEF, 0xBB, 0xBF})
	csvw := csv.NewWriter(salCSV)
	csvw.Comma = ';'
	csvw.Write([]string{"linea", "estado", "legajo", "nombre", "sucursal", "fecha", "tipo", "importe", "codigo_error", "mensaje_error"})

	for _, r := range resultados {
		if r.aceptado() {
			csvw.Write(filaAceptado(r))
			continue
		}
		est.Rechazados++
		fmt.Fprintf(salErrores, "LINEA %05d  [%s]\n", r.nro, r.texto)
		for _, e := range r.errores {
			est.RechazosPorCodigo[e.Codigo]++
			fmt.Fprintf(salErrores, "             - %s\n", e)
		}
		csvw.Write(filaRechazado(r))
	}

	// ----- listado.txt y aceptados.txt (orden por sucursal) -----
	listado := NuevoListado(salListado, lineasPorHoja, fechaProceso)
	var (
		hayAnterior  bool    // ya se imprimio al menos un aceptado
		sucAnterior  int     // clave del corte de control
		cantSucursal int     // acumuladores de la sucursal actual
		totSucursal  Importe //
	)
	for _, r := range aceptados {
		reg := r.reg

		// Corte de control: cambio la sucursal
		if !hayAnterior || reg.Sucursal != sucAnterior {
			if hayAnterior {
				listado.TotalSucursal(sucAnterior, cantSucursal, totSucursal)
			}
			listado.InicioSucursal(reg.Sucursal)
			sucAnterior, cantSucursal, totSucursal, hayAnterior = reg.Sucursal, 0, 0, true
		}

		listado.Detalle(reg)
		cantSucursal++
		totSucursal += reg.ImporteConSigno()
		est.TotalGeneral += reg.ImporteConSigno()
		est.Aceptados++

		salAceptados.Write(codificar(reg.FormatoSalida()+"\n", cod))
	}
	if hayAnterior {
		listado.TotalSucursal(sucAnterior, cantSucursal, totSucursal) // ultimo corte
	}
	listado.TotalGeneral(est)

	// ----- Cierre: confirmar salidas (renombrar los .tmp) -----
	csvw.Flush()
	if e := csvw.Error(); e != nil {
		return est, nuevoError(CodArchivo, "%v", e)
	}
	for _, s := range salidas {
		if e := s.Confirmar(); e != nil {
			return est, nuevoError(CodArchivo, "%v", e)
		}
	}
	return est, nil
}

// filaAceptado arma la fila del CSV de un registro aceptado (campos formateados).
func filaAceptado(r *resultado) []string {
	return []string{
		strconv.Itoa(r.nro),
		"ACEPTADO",
		fmt.Sprintf("%06d", r.reg.Legajo),
		r.reg.Nombre,
		fmt.Sprintf("%03d", r.reg.Sucursal),
		r.reg.Fecha.Format("02/01/2006"),
		string(r.reg.Tipo),
		r.reg.ImporteConSigno().Plano(),
		"",
		"",
	}
}

// filaRechazado arma la fila del CSV de un registro rechazado: campos tal
// como vinieron, y todos sus codigos y mensajes separados por " | ".
func filaRechazado(r *resultado) []string {
	codigos := make([]string, len(r.errores))
	mensajes := make([]string, len(r.errores))
	for i, e := range r.errores {
		codigos[i] = e.Codigo
		mensajes[i] = e.Texto()
	}
	fila := []string{strconv.Itoa(r.nro), "RECHAZADO"}
	fila = append(fila, CamposCrudos(r.texto)...)
	return append(fila, strings.Join(codigos, " | "), strings.Join(mensajes, " | "))
}
