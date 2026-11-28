// Programa listado: proceso batch que lee un archivo plano de ancho fijo,
// valida sus registros y genera un listado con corte de control.
//
// # Que hace
//
// Lee un archivo de movimientos (cobros y devoluciones) con un header, los
// registros de detalle y un trailer. Controla el archivo, valida cada
// registro, ordena los aceptados por sucursal y produce cuatro salidas:
//
//   - salida/listado.txt      listado de ACEPTADOS con cabecera, salto de hoja,
//     corte por sucursal, total general y resumen de errores por codigo.
//   - salida/aceptados.txt    los aceptados regrabados en ancho fijo, ordenados
//     por sucursal (para el proceso siguiente).
//   - salida/errores.txt      los rechazados: linea original y sus errores.
//   - salida/operaciones.csv  TODAS las operaciones (aceptadas y rechazadas),
//     con codigo y mensaje de error en las rechazadas. Se abre con Excel.
//
// # Etapas (proceso.go)
//
//  1. LEER: lee el archivo completo, valida el header y controla que el
//     trailer exista y que su cantidad coincida. Si algo falla se rechaza el
//     archivo antes de generar ninguna salida.
//  2. VALIDAR: valida cada registro y rechaza los movimientos con fecha
//     posterior a la fecha de proceso (E016). Con -ordenar (por defecto) ordena los
//     aceptados por sucursal; con -ordenar=false exige que vengan ordenados
//     y rechaza los que no (E014).
//  3. GRABAR: errores.txt y operaciones.csv en el orden original del archivo;
//     listado.txt y aceptados.txt en orden de sucursal, con corte de control.
//
// # Errores con codigo unificado (errores.go)
//
//   - E0xx: error de registro. Se rechaza el registro y el proceso sigue.
//   - F0xx: error grave de archivo. Se rechaza el archivo completo y no se
//     genera ninguna salida.
//
// Para ver el catalogo:  go run . -catalogo
//
// # Codigos de retorno (RC)
//
//	0    proceso correcto, haya o no registros rechazados (E0xx)
//	200  error grave (F0xx): archivo rechazado, no se generaron salidas
//
// # Archivos del codigo
//
//   - doc.go           esta documentacion.
//   - main.go          punto de entrada: parametros, log y codigo de retorno.
//   - proceso.go       las tres etapas: leer, validar/ordenar y grabar.
//   - registro.go      layout del detalle y de aceptados.txt, separacion y validaciones.
//   - control.go       header y trailer: layout y validacion.
//   - errores.go       catalogo unificado de codigos de error.
//   - importe.go       tipo Importe (centavos en un int64), lectura con coma y formatos.
//   - listado.go       reporte impreso: cabeceras, saltos de hoja, totales y resumen.
//   - archivos.go      lectura con codificacion (UTF-8 / Latin-1) y salidas con temporal.
//   - *_test.go        pruebas automaticas (go test -v).
//
// # Uso
//
// El parametro -fecha (fecha de proceso, AAAAMMDD) es OBLIGATORIO. Si falta
// o es invalido el programa termina con F009 y RC=200.
//
//	go run . -fecha 20261128                          (valores por defecto)
//	go run . -fecha 20261128 -lineas 30               (30 lineas por hoja, minimo 15)
//	go run . -fecha 20261128 -entrada x.txt -salida o (otros archivos)
//	go run . -fecha 20261128 -codificacion latin1     (entrada en Latin-1)
//	go run . -fecha 20261128 -ordenar=false           (exigir entrada ordenada)
//	go run . -catalogo                                (lista los codigos de error)
//	go test -v                                        (corre las pruebas)
package main
