package main

// Este archivo contiene el "programa principal" (la PROCEDURE DIVISION):
//
//   main()     lee los parametros, escribe el log y termina con el codigo de
//              retorno (RC) que corresponda.
//   procesar() abre los archivos, valida el header, recorre los detalles
//              registro por registro, controla el corte por sucursal, valida
//              el trailer y, si todo esta bien, confirma las salidas.
//
// La descripcion general del programa esta en doc.go.

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Codigos de retorno para el planificador (Control-M, cron, etc.).
//
// Los registros rechazados (E0xx) NO cambian el RC: son parte normal del
// proceso y quedan informados en errores.txt, operaciones.csv y el listado.
// Solo un error grave (F0xx) hace terminar con error.
const (
	rcOK    = 0   // proceso correcto (haya o no registros rechazados)
	rcError = 200 // error grave (F0xx): archivo rechazado, no se generan salidas
)

func main() {
	entrada := flag.String("entrada", "datos/entrada.txt", "archivo de entrada (ancho fijo)")
	dirSalida := flag.String("salida", "salida", "directorio donde se graban las salidas")
	lineas := flag.Int("lineas", 20, "lineas por hoja del listado (minimo 15)")
	codif := flag.String("codificacion", "utf8", "codificacion de la entrada y de aceptados.txt: utf8 o latin1")
	verCatalogo := flag.Bool("catalogo", false, "muestra el catalogo de codigos de error y termina")
	flag.Parse()

	if *verCatalogo {
		imprimirCatalogo(os.Stdout)
		return
	}

	// Log con fecha y hora: es lo que queda en el "spool" del planificador.
	log.SetOutput(os.Stdout)
	log.SetFlags(log.Ldate | log.Ltime)

	log.Print("INICIO programa LISTADO")
	log.Printf("PARAMETROS entrada=%s salida=%s lineas=%d codificacion=%s", *entrada, *dirSalida, *lineas, *codif)

	cod, err := ParsearCodificacion(*codif)
	if err != nil {
		terminarConError(nuevoError(CodParametro, "%v", err))
	}
	if *lineas < 15 {
		terminarConError(nuevoError(CodParametro, "lineas por hoja debe ser al menos 15, se indico %d", *lineas))
	}

	est, err := procesar(*entrada, *dirSalida, *lineas, cod)
	if err != nil {
		terminarConError(err)
	}

	log.Printf("LEIDOS=%d ACEPTADOS=%d RECHAZADOS=%d TOTAL ACEPTADOS=%s",
		est.Leidos, est.Aceptados, est.Rechazados, est.TotalGeneral.Editado())
	log.Printf("SALIDAS en %s: listado.txt, aceptados.txt, errores.txt, operaciones.csv", *dirSalida)

	if est.Rechazados > 0 {
		log.Printf("AVISO hubo %d registros rechazados (ver errores.txt / operaciones.csv)", est.Rechazados)
	}
	log.Printf("FIN RC=%d", rcOK)
	os.Exit(rcOK)
}

func terminarConError(err error) {
	log.Printf("ERROR %v", err)
	log.Printf("FIN RC=%d (no se generaron salidas)", rcError)
	os.Exit(rcError)
}

// procesar hace todo el trabajo. Devuelve las estadisticas o un error de
// archivo (F0xx). Si devuelve error, los temporales se borran y no queda
// ninguna salida nueva.
func procesar(rutaEntrada, dirSalida string, lineasPorHoja int, cod Codificacion) (est Estadisticas, err error) {
	est.RechazosPorCodigo = map[string]int{}

	// ---------------- APERTURA (OPEN INPUT / OPEN OUTPUT) ---------------
	fEntrada, errA := os.Open(rutaEntrada)
	if errA != nil {
		return est, nuevoError(CodArchivo, "%v", errA)
	}
	defer fEntrada.Close()

	if errA := os.MkdirAll(dirSalida, 0o755); errA != nil {
		return est, nuevoError(CodArchivo, "%v", errA)
	}

	var salidas []*ArchivoSalida
	// Si el proceso termina con error, se descartan todos los temporales.
	defer func() {
		if err != nil {
			for _, s := range salidas {
				s.Descartar()
			}
		}
	}()
	for _, nombre := range []string{"listado.txt", "aceptados.txt", "errores.txt", "operaciones.csv"} {
		s, errA := CrearSalida(filepath.Join(dirSalida, nombre))
		if errA != nil {
			return est, nuevoError(CodArchivo, "%v", errA)
		}
		salidas = append(salidas, s)
	}
	salListado, salAceptados, salErrores, salCSV := salidas[0], salidas[1], salidas[2], salidas[3]

	// CSV con separador ";" (la coma ya se usa como decimal). Se graba en
	// UTF-8 con BOM para que Excel muestre bien la Ñ y las tildes.
	salCSV.Write([]byte{0xEF, 0xBB, 0xBF}) // BOM de UTF-8
	csvw := csv.NewWriter(salCSV)
	csvw.Comma = ';'
	csvw.Write([]string{"linea", "estado", "legajo", "nombre", "sucursal", "fecha", "tipo", "importe", "codigo_error", "mensaje_error"})

	lector := NuevoLector(fEntrada, cod)

	// ---------------- HEADER: tiene que ser el primer registro ----------
	linea, errL := lector.Leer()
	if errors.Is(errL, io.EOF) {
		return est, nuevoError(CodArchivoVacio, "%s", rutaEntrada)
	}
	if errL != nil && !errors.Is(errL, errCodificacion) {
		return est, nuevoError(CodArchivo, "%v", errL)
	}
	header, eh := ParsearHeader(linea)
	if eh != nil {
		return est, eh.conLinea(lector.NroLinea)
	}
	log.Printf("HEADER fecha de proceso %s", header.FechaProceso.Format("02/01/2006"))

	listado := NuevoListado(salListado, lineasPorHoja, header.FechaProceso)

	// ---------------- VARIABLES DE CONTROL ------------------------------
	var (
		trailer      *Trailer
		hayAnterior  bool    // ya procesamos al menos un registro aceptado
		sucAnterior  int     // clave del corte de control
		cantSucursal int     // acumuladores del corte
		totSucursal  Importe //
	)

	// ---------------- DETALLES: lectura secuencial hasta el trailer -----
	for {
		linea, errL := lector.Leer()
		if errors.Is(errL, io.EOF) {
			break // AT END
		}
		if errL != nil && !errors.Is(errL, errCodificacion) {
			return est, nuevoError(CodArchivo, "%v", errL)
		}
		if strings.TrimSpace(linea) == "" {
			continue // las lineas en blanco se ignoran
		}
		if trailer != nil {
			return est, nuevoError(CodDespuesTrailer, "linea %d", lector.NroLinea)
		}
		if EsTrailer(linea) {
			t, et := ParsearTrailer(linea)
			if et != nil {
				return est, et.conLinea(lector.NroLinea)
			}
			trailer = &t
			continue
		}

		est.Leidos++

		// ----- Validaciones -----
		var reg Registro
		var errores []*ErrorValidacion
		if errL != nil {
			errores = []*ErrorValidacion{nuevoError(CodCodificacion, "")}
		} else {
			reg, errores = ParsearRegistro(linea)
		}
		// El corte de control necesita la entrada ordenada por sucursal
		// (como un SORT previo en el JCL).
		if len(errores) == 0 && hayAnterior && reg.Sucursal < sucAnterior {
			errores = append(errores, nuevoError(CodSecuencia, "sucursal %03d despues de %03d", reg.Sucursal, sucAnterior))
		}

		// ----- Registro rechazado -----
		if len(errores) > 0 {
			est.Rechazados++
			codigos := make([]string, len(errores))
			mensajes := make([]string, len(errores))

			fmt.Fprintf(salErrores, "LINEA %05d  [%s]\n", lector.NroLinea, linea)
			for i, e := range errores {
				est.RechazosPorCodigo[e.Codigo]++
				codigos[i] = e.Codigo
				mensajes[i] = e.Texto()
				fmt.Fprintf(salErrores, "             - %s\n", e)
			}

			fila := []string{strconv.Itoa(lector.NroLinea), "RECHAZADO"}
			fila = append(fila, CamposCrudos(linea)...)
			fila = append(fila, strings.Join(codigos, " | "), strings.Join(mensajes, " | "))
			csvw.Write(fila)
			continue
		}

		// ----- Corte de control por sucursal -----
		if !hayAnterior || reg.Sucursal != sucAnterior {
			if hayAnterior {
				listado.TotalSucursal(sucAnterior, cantSucursal, totSucursal)
			}
			listado.InicioSucursal(reg.Sucursal)
			sucAnterior = reg.Sucursal
			cantSucursal = 0
			totSucursal = 0
			hayAnterior = true
		}

		// ----- Registro aceptado -----
		listado.Detalle(reg)
		cantSucursal++
		totSucursal += reg.ImporteConSigno()
		est.TotalGeneral += reg.ImporteConSigno()
		est.Aceptados++

		salAceptados.Write(codificar(reg.FormatoSalida()+"\n", cod)) // WRITE del registro de salida
		csvw.Write([]string{
			strconv.Itoa(lector.NroLinea),
			"ACEPTADO",
			fmt.Sprintf("%06d", reg.Legajo),
			reg.Nombre,
			fmt.Sprintf("%03d", reg.Sucursal),
			reg.Fecha.Format("02/01/2006"),
			string(reg.Tipo),
			reg.ImporteConSigno().Plano(),
			"",
			"",
		})
	}

	// ---------------- TRAILER: control de integridad --------------------
	if trailer == nil {
		return est, nuevoError(CodFaltaTrailer, "")
	}
	if trailer.Cantidad != est.Leidos {
		return est, nuevoError(CodCantidadTrailer, "el trailer informa %d y se leyeron %d", trailer.Cantidad, est.Leidos)
	}
	log.Printf("TRAILER control OK: %d registros", trailer.Cantidad)

	// ---------------- FIN: ultimo corte y totales -----------------------
	if hayAnterior {
		listado.TotalSucursal(sucAnterior, cantSucursal, totSucursal)
	}
	listado.TotalGeneral(est)

	// ---------------- CIERRE (CLOSE): confirmar salidas -----------------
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
