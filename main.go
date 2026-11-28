package main

// Punto de entrada del programa.
//
//   main()             lee los parametros de la linea de comandos, inicia el
//                      log, llama a procesar() (proceso.go) y termina con el
//                      codigo de retorno (RC) que corresponda.
//   terminarConError() informa un error grave en el log y termina con RC=200.
//
// La descripcion general del programa esta en doc.go y en README.md.

import (
	"flag"
	"log"
	"os"
	"time"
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
	ordenar := flag.Bool("ordenar", true, "ordena los aceptados por sucursal; con -ordenar=false se exige la entrada ordenada (E014)")
	fecha := flag.String("fecha", "", "OBLIGATORIO: fecha de proceso AAAAMMDD (se rechazan los movimientos posteriores)")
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
	log.Printf("PARAMETROS entrada=%s salida=%s lineas=%d codificacion=%s ordenar=%t fecha=%s",
		*entrada, *dirSalida, *lineas, *codif, *ordenar, *fecha)

	cod, err := ParsearCodificacion(*codif)
	if err != nil {
		terminarConError(nuevoError(CodParametro, "%v", err))
	}
	if *lineas < 15 {
		terminarConError(nuevoError(CodParametro, "lineas por hoja debe ser al menos 15, se indico %d", *lineas))
	}

	// La fecha de proceso es OBLIGATORIA: sin ella no se puede saber que
	// movimientos son futuros.
	if *fecha == "" {
		terminarConError(nuevoError(CodParametro, "falta el parametro obligatorio -fecha AAAAMMDD"))
	}
	fechaProceso, err := time.Parse("20060102", *fecha)
	if err != nil {
		terminarConError(nuevoError(CodParametro, "fecha %q invalida, se espera AAAAMMDD", *fecha))
	}

	est, err := procesar(*entrada, *dirSalida, *lineas, cod, *ordenar, fechaProceso)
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
