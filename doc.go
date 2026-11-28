// Programa listado: proceso batch de ejemplo, al estilo COBOL / Natural.
//
// # Que hace
//
// Lee un archivo plano de ancho fijo con movimientos (cobros y devoluciones),
// controla el archivo con un header y un trailer, valida cada registro y
// produce cuatro salidas:
//
//   - salida/listado.txt      listado de ACEPTADOS con cabecera, salto de hoja,
//     corte por sucursal, total general y resumen de errores por codigo.
//   - salida/aceptados.txt    los aceptados regrabados en ancho fijo, con el
//     importe en decimal implicito (para el proceso siguiente).
//   - salida/errores.txt      los rechazados: linea original y sus errores.
//   - salida/operaciones.csv  TODAS las operaciones (aceptadas y rechazadas),
//     con codigo y mensaje de error en las rechazadas. Se abre con Excel.
//
// # Errores con codigo unificado
//
// Todos los errores salen de un catalogo unico (errores.go):
//
//   - E0xx: error de registro. Se rechaza el registro y el proceso sigue.
//   - F0xx: error de archivo. Se rechaza el archivo completo y no se
//     genera ninguna salida.
//
// Para ver el catalogo:  go run . -catalogo
//
// # Codigos de retorno (RC)
//
//	0  todo correcto
//	4  correcto, pero hubo registros rechazados (E0xx)
//	8  archivo rechazado o error grave (F0xx); no se generaron salidas
//
// # Flujo
//
//	OPEN entrada y salidas (temporales .tmp)
//	  |
//	READ header ---- invalido ----> F003/F004, RC=8
//	  |
//	READ detalle  <------------------------------------+
//	  |                                                |
//	  +-- es TRL? --> guardar trailer -----------------+
//	  |                                                |
//	ParsearRegistro + secuencia                        |
//	  |                    |                           |
//	rechazado            aceptado                      |
//	  |                    |                           |
//	errores.txt      cambio de sucursal? -> subtotal   |
//	operaciones.csv  detalle en listado.txt            |
//	                 aceptados.txt, operaciones.csv    |
//	                 acumular totales -----------------+
//	  |
//	AT END: falta trailer o cantidad distinta -> F005/F007, RC=8
//	  |
//	ultimo subtotal, total general, resumen de errores
//	CLOSE: renombrar .tmp a definitivos, RC=0 o 4
//
// # Archivos del codigo
//
//   - doc.go           esta documentacion.
//   - main.go          programa principal: parametros, log, RC y ciclo de proceso.
//   - registro.go      layout del detalle y de aceptados.txt, separacion y validaciones.
//   - control.go       header y trailer: layout y validacion.
//   - errores.go       catalogo unificado de codigos de error.
//   - importe.go       tipo Importe (centavos en un int64), lectura con coma y edicion.
//   - listado.go       reporte impreso: cabeceras, saltos de hoja, totales y resumen.
//   - archivos.go      lectura con codificacion (UTF-8 / Latin-1) y salidas con temporal.
//   - *_test.go        pruebas automaticas (go test -v).
//
// # Uso
//
//	go run .                                   (valores por defecto)
//	go run . -lineas 30                        (30 lineas por hoja, minimo 15)
//	go run . -entrada otro.txt -salida out     (otros archivos)
//	go run . -codificacion latin1              (entrada en Latin-1)
//	go run . -catalogo                         (lista los codigos de error)
//	go test -v                                 (corre las pruebas)
package main
