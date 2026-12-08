# listado-go

Proceso batch en Go que lee un archivo plano de **ancho fijo**, valida sus registros con
**códigos de error unificados**, los **ordena por sucursal** y genera un **listado con corte de
control y salto de página**, además de un archivo de aceptados, un archivo de errores y un CSV
con todas las operaciones.

## Objetivo

- Reproducir en Go un **proceso batch típico de mainframe**: lectura de ancho fijo, validaciones con códigos de error, orden por sucursal y listado con corte de control.
- Servir de referencia para migrar procesos COBOL/Natural a Go con el mismo comportamiento y los mismos códigos de retorno.

## Contenido

- [Inicio rápido](#inicio-rápido)
- [Archivos del proyecto](#archivos-del-proyecto)
- [Parámetros](#parámetros)
- [Salidas](#salidas)
- [Cómo funciona](#cómo-funciona)
- [Ordenamiento por sucursal](#ordenamiento-por-sucursal)
- [Validaciones y catálogo de errores](#validaciones-y-catálogo-de-errores)
- [Códigos de retorno y log](#códigos-de-retorno-y-log)
- [Diseños de registro](#diseños-de-registro)
- [Qué hace cada archivo](#qué-hace-cada-archivo)
- [Pruebas](#pruebas)
- [Notas técnicas](#notas-técnicas)

## Inicio rápido

Requiere Go 1.22 o superior.

```
git clone https://github.com/facundogirardi/listado-go.git
cd listado-go
go run . -fecha 20261128
```

El programa lee `datos/entrada.txt` y graba las salidas en la carpeta `salida/`. El parámetro
`-fecha` (fecha de proceso) es **obligatorio**.

## Archivos del proyecto

| Archivo | Para qué es |
|---|---|
| `main.go` | Punto de entrada: lee los parámetros, escribe el log y termina con el código de retorno |
| `proceso.go` | El proceso completo en tres etapas: leer, validar y ordenar, y grabar las salidas |
| `registro.go` | Diseño del registro de detalle y de `aceptados.txt`; separación de campos y validaciones |
| `control.go` | Diseño y validación del header y del trailer |
| `errores.go` | Catálogo unificado de códigos y mensajes de error |
| `importe.go` | Manejo de importes con coma decimal, sin errores de redondeo |
| `listado.go` | Armado del listado: cabeceras, saltos de página, corte de control y totales |
| `archivos.go` | Lectura con codificación (UTF-8 / Latin-1) y grabación segura con archivos temporales |
| `doc.go` | Documentación general del programa (la muestra `go doc`) |
| `importe_test.go` | Pruebas de importes, registros, formato de salida y catálogo |
| `proceso_test.go` | Pruebas del proceso completo: ordenamiento, errores de archivo, codificación |
| `datos/entrada.txt` | Archivo de entrada de ejemplo, con errores a propósito |
| `go.mod` | Definición del módulo de Go |
| `.gitignore` | Excluye del repositorio las salidas generadas y los binarios |
| `.gitattributes` | Evita que git modifique los fines de línea de los archivos de datos |

## Parámetros

| Parámetro | Por defecto | Descripción |
|---|---|---|
| `-fecha` | **obligatorio** | Fecha de proceso en formato `AAAAMMDD`. Se imprime en el listado y se rechazan los movimientos con fecha posterior (E016). Si falta o es inválida: F009 y RC=200 |
| `-entrada` | `datos/entrada.txt` | Archivo de entrada de ancho fijo |
| `-salida` | `salida` | Carpeta donde se graban las salidas (se crea si no existe) |
| `-lineas` | `20` | Líneas por página del listado (mínimo 15) |
| `-codificacion` | `utf8` | Codificación de la entrada y de `aceptados.txt`: `utf8` o `latin1` |
| `-ordenar` | `true` | Ordena los aceptados por sucursal. Con `-ordenar=false` exige que la entrada venga ordenada |
| `-catalogo` | | Muestra el catálogo de códigos de error y termina |

Ejemplos:

```
go run . -fecha 20261128
go run . -fecha 20261128 -lineas 30
go run . -fecha 20261128 -entrada otro.txt -salida resultados
go run . -fecha 20261128 -codificacion latin1
go run . -fecha 20261128 -ordenar=false
go run . -catalogo
```

`-catalogo` es el único caso que no necesita `-fecha`, porque solo muestra la lista de errores y
termina.

### La fecha de proceso

La fecha la informa quien ejecuta el programa, normalmente el planificador, con la fecha del día
de negocio. Para reprocesar un día anterior alcanza con pasarle otra fecha.

- **Movimientos futuros:** se rechaza con **E016** todo movimiento cuya fecha sea **posterior** a
  la fecha de proceso. Los movimientos del mismo día se aceptan.
- **Listado:** la cabecera muestra esta fecha como `PROCESO:`.
- **Log:** se registran la fecha del parámetro y la del header. La del header solo se valida en su
  formato; no se compara con el parámetro.

## Salidas

Todas se graban en la carpeta indicada en `-salida`.

| Archivo | Contenido | Orden |
|---|---|---|
| `listado.txt` | Listado de **aceptados** con cabecera por página, corte de control por sucursal con subtotales, total general, contadores y resumen de errores por código | Por sucursal |
| `aceptados.txt` | Los aceptados en ancho fijo, para el proceso siguiente | Por sucursal |
| `errores.txt` | Cada rechazado: número de línea, línea original y todos sus errores con código | Original del archivo |
| `operaciones.csv` | **Todas** las operaciones. Las rechazadas llevan código y mensaje de error | Original del archivo |

`errores.txt` y `operaciones.csv` respetan el orden del archivo para que el número de línea informado
se pueda ubicar fácilmente en la entrada.

### Ejemplo de `listado.txt`

```
EMPRESA DEMO S.A.             LISTADO DE MOVIMIENTOS ACEPTADOS        HOJA:    1
PROGRAMA: LISTADO                 PROCESO: 28/11/2026  EMITIDO: 28/11/2026 13:54
--------------------------------------------------------------------------------
LEGAJO  NOMBRE                          FECHA       TIPO                 IMPORTE
--------------------------------------------------------------------------------
SUCURSAL: 001
000101  PEREZ JUAN                      01/11/2026  COBRO               1.500,00
000104  FERNANDEZ JORGE                 04/11/2026  DEVOLUCION            -75,25
...
                                                                 ---------------
                                    TOTAL SUCURSAL 001 (7 movs.)       15.546,82
```

Al final del listado:

```
================================================================================
                              TOTAL GENERAL ACEPTADOS (21 movs.)    1.267.330,52
================================================================================
REGISTROS LEIDOS    :     31
REGISTROS ACEPTADOS :     21
REGISTROS RECHAZADOS:     10

RESUMEN DE ERRORES POR CODIGO (detalle en errores.txt / operaciones.csv)
  CODIGO DESCRIPCION                                                    CANTIDAD
  E001   largo de registro incorrecto                                          1
  E002   legajo no numerico                                                    2
  ...
```

- Cada página empieza con la cabecera: número de hoja, fecha de proceso (parámetro `-fecha`) y fecha de emisión.
- Si una sucursal sigue en la página siguiente, se repite como `SUCURSAL: 002 (continuacion)`.
- Los subtotales, el total general y la tabla de errores nunca quedan partidos entre dos páginas.
- Las páginas se separan con el carácter de salto de página (form feed, `\f`).

### Ejemplo de `errores.txt`

```
LINEA 00004  [00A103LOPEZ MARIA                   00120261103      300,00C]
             - E002 legajo no numerico: "00A103"
LINEA 00026  [ABC                                 01A2026             abcZ]
             - E002 legajo no numerico: "ABC   "
             - E004 nombre vacio
             - E005 sucursal no numerica: "01A"
             ...
```

### Ejemplo de `operaciones.csv`

```
linea;estado;legajo;nombre;sucursal;fecha;tipo;importe;codigo_error;mensaje_error
2;ACEPTADO;000101;PEREZ JUAN;001;01/11/2026;C;1500,00;;
4;RECHAZADO;00A103;LOPEZ MARIA;001;20261103;C;300,00;E002;"legajo no numerico: ""00A103"""
```

- Separador `;`, porque la coma es el decimal. UTF-8 con BOM, para que Excel muestre bien la Ñ.
- En los aceptados, los campos van formateados: fecha `dd/mm/aaaa` e importe con signo (las
  devoluciones en negativo).
- En los rechazados, los campos van tal como vinieron. Si hay varios errores, los códigos y los
  mensajes van separados por ` | ` (ejemplo: `E002 | E004`).

## Cómo funciona

El proceso tiene tres etapas ([proceso.go](proceso.go)):

```
 ETAPA 1: LEER
   leer header ───────── inválido ──► F003/F004 ──► RC=200 (no se genera nada)
   leer todos los detalles hasta el trailer
   controlar trailer ─── falta o cantidad distinta ──► F005/F007 ──► RC=200
        │
 ETAPA 2: VALIDAR Y ORDENAR
   validar cada registro ──► aceptado / rechazado (con sus códigos de error)
   fecha posterior a -fecha ──► rechazar con E016
   -ordenar=true  ──► ordenar los aceptados por sucursal
   -ordenar=false ──► rechazar con E014 los que vienen fuera de orden
        │
 ETAPA 3: GRABAR (en archivos .tmp)
   errores.txt y operaciones.csv ◄── todos, en orden original
   listado.txt y aceptados.txt   ◄── aceptados, en orden de sucursal
        │                              con corte de control:
        │                              ¿cambió la sucursal? ──► subtotal + título nuevo
   último subtotal, total general, resumen de errores
   renombrar .tmp a nombres definitivos ──► RC=0
```

**Corte de control:** el programa recorre los aceptados ya ordenados y compara la sucursal de cada
registro con la anterior. Cuando cambia, imprime el subtotal de la sucursal que terminó (cantidad e
importe), pone los acumuladores en cero e imprime el título de la nueva. Al terminar imprime el
subtotal de la última sucursal y el total general.

**Grabación segura:** las salidas se graban primero como `nombre.tmp` y solo al final, si todo salió
bien, se renombran a su nombre definitivo. Si hay un error grave, los temporales se borran. Nunca
quedan salidas a medias, y las de una corrida anterior correcta no se pisan.

## Ordenamiento por sucursal

El corte de control necesita que todos los registros de una sucursal estén juntos. Por eso el
programa ordena los aceptados por sucursal antes de armar el listado.

- **Ordenamiento estable:** dentro de cada sucursal se respeta el orden en que venían los
  registros en el archivo.
- **Lo que se ordena:** solo `listado.txt` y `aceptados.txt`. `errores.txt` y `operaciones.csv`
  quedan en el orden original.
- **Memoria:** para poder ordenar, el programa carga todo el archivo. Con miles o cientos de miles
  de registros no es un problema. Para archivos muy grandes (varios GB) conviene ordenarlos antes
  con una herramienta externa y correr con `-ordenar=false`.

Con `-ordenar=false` el programa no ordena: exige que la entrada venga ordenada. Cada aceptado se
compara con el último aceptado y, si su sucursal es menor, se rechaza con
**E014 registro fuera de secuencia**. Por ejemplo, con sucursales `002, 001, 002, 001` se aceptan
las dos `002` y se rechazan las dos `001`.

## Validaciones y catálogo de errores

Cada registro se valida en tres niveles y se informan **todos** sus errores, no solo el primero:

1. **Estructura:** que el largo sea exactamente 60 caracteres. Si no lo es, no se puede confiar en
   ninguna posición y no se valida nada más (E001).
2. **Formato:** que cada campo tenga el formato que corresponde (E002 a E011, E013).
3. **Negocio:** reglas propias del proceso. Que el importe sea mayor a cero (E012) y que el
   movimiento no tenga fecha posterior a la fecha de proceso (E016).

Todos los errores salen de un catálogo único ([errores.go](errores.go)). El mismo código aparece en
`errores.txt`, en `operaciones.csv`, en el resumen del listado y en el log. Cada error tiene tres
partes: **código** (fijo), **mensaje** (fijo) y **detalle** (el dato concreto de ese caso). Por
ejemplo: `E006 fecha invalida: "20261340"`.

### E0xx: errores de registro

Se rechaza el registro y el proceso sigue. El programa termina con RC=0.

| Código | Mensaje |
|--------|---------|
| E001 | largo de registro incorrecto |
| E002 | legajo no numérico |
| E003 | legajo en cero |
| E004 | nombre vacío |
| E005 | sucursal no numérica |
| E006 | fecha inválida |
| E007 | importe vacío |
| E008 | importe sin coma decimal |
| E009 | importe con parte entera inválida (por ejemplo, con punto de miles) |
| E010 | importe sin 2 decimales |
| E011 | importe fuera de rango |
| E012 | importe debe ser mayor a cero |
| E013 | tipo de movimiento inválido (se espera C o D) |
| E014 | registro fuera de secuencia por sucursal (solo con `-ordenar=false`) |
| E015 | caracteres inválidos para la codificación indicada |
| E016 | fecha posterior a la fecha de proceso (parámetro `-fecha`) |

### F0xx: errores graves

Se rechaza el archivo completo, no se genera ninguna salida y el programa termina con RC=200.

| Código | Mensaje |
|--------|---------|
| F001 | error de lectura o grabación de archivos |
| F002 | archivo de entrada vacío |
| F003 | falta el header o es inválido |
| F004 | fecha de proceso del header inválida |
| F005 | falta el trailer: archivo incompleto |
| F006 | trailer inválido |
| F007 | la cantidad del trailer no coincide con lo leído |
| F008 | hay registros después del trailer |
| F009 | parámetro inválido (por ejemplo, falta `-fecha` o tiene formato incorrecto) |

**Para agregar un error nuevo:**
1. Definí la constante en `errores.go`.
2. Agregá su mensaje en el mapa `catalogo`.
3. Usalo con `nuevoError(Codigo, "detalle")`.

Si se usa un código que no está en el catálogo, el programa se detiene (panic) para que se corrija.

## Códigos de retorno y log

| RC | Significado |
|----|-------------|
| 0   | Proceso correcto, **haya o no registros rechazados**. Los rechazos quedan informados en `errores.txt`, `operaciones.csv`, el listado y el log |
| 200 | Error grave (F0xx): se rechazó el archivo y **no se generó ninguna salida** |

> `go run` muestra `exit status 200`, pero hacia afuera devuelve siempre 1. Para ver el código
> real, compilá y ejecutá el programa: `go build -o listado.exe .`, después `.\listado.exe` y
> `echo $LASTEXITCODE`.

El programa escribe por pantalla un log con fecha y hora:

```
2026/11/28 14:05:27 INICIO programa LISTADO
2026/11/28 14:05:27 PARAMETROS entrada=datos/entrada.txt salida=salida lineas=20 codificacion=utf8 ordenar=true fecha=20261128
2026/11/28 14:05:27 HEADER fecha de proceso 28/11/2026
2026/11/28 14:05:27 TRAILER control OK: 31 registros
2026/11/28 14:05:27 FECHA DE PROCESO 28/11/2026 (parametro -fecha); fecha del header 28/11/2026
2026/11/28 14:05:27 ORDEN aceptados ordenados por sucursal
2026/11/28 14:05:27 LEIDOS=31 ACEPTADOS=21 RECHAZADOS=10 TOTAL ACEPTADOS=1.267.330,52
2026/11/28 14:05:27 SALIDAS en salida: listado.txt, aceptados.txt, errores.txt, operaciones.csv
2026/11/28 14:05:27 AVISO hubo 10 registros rechazados (ver errores.txt / operaciones.csv)
2026/11/28 14:05:27 FIN RC=0
```

Con un error grave:

```
2026/11/28 14:05:27 ERROR F009 parametro invalido: falta el parametro obligatorio -fecha AAAAMMDD
2026/11/28 14:05:27 FIN RC=200 (no se generaron salidas)
```

## Diseños de registro

Las posiciones empiezan en 1 y se cuentan en caracteres. El archivo de entrada tiene esta
estructura:

```
HDR...        ← header (primera línea)
detalle       ┐
detalle       │ registros de movimientos
...           ┘
TRL...        ← trailer (última línea)
```

Las líneas en blanco se ignoran.

### Header (60 posiciones)

| Pos.  | Largo | Campo            | Formato  |
|-------|-------|------------------|----------|
| 01-03 | 3     | Tipo de registro | `HDR`    |
| 04-11 | 8     | Fecha de proceso | AAAAMMDD |
| 12-60 | 49    | Relleno          | espacios |

### Detalle (60 posiciones)

| Pos.  | Largo | Campo    | Formato |
|-------|-------|----------|---------|
| 01-06 | 6     | Legajo   | numérico, distinto de cero |
| 07-36 | 30    | Nombre   | alfanumérico, obligatorio |
| 37-39 | 3     | Sucursal | numérico |
| 40-47 | 8     | Fecha    | AAAAMMDD, fecha existente |
| 48-59 | 12    | Importe  | coma decimal con 2 decimales, alineado a derecha, mayor a cero: `     1500,00` |
| 60    | 1     | Tipo     | `C` cobro (suma) / `D` devolución (resta) |

### Trailer (60 posiciones)

| Pos.  | Largo | Campo            | Formato |
|-------|-------|------------------|---------|
| 01-03 | 3     | Tipo de registro | `TRL` |
| 04-12 | 9     | Cantidad         | cantidad de detalles, sin contar header ni trailer |
| 13-60 | 48    | Relleno          | espacios |

### `aceptados.txt` (62 posiciones)

| Pos.  | Largo | Campo    | Formato |
|-------|-------|----------|---------|
| 01-06 | 6     | Legajo   | ceros a la izquierda |
| 07-36 | 30    | Nombre   | espacios a la derecha |
| 37-39 | 3     | Sucursal | ceros a la izquierda |
| 40-47 | 8     | Fecha    | AAAAMMDD |
| 48-61 | 14    | Importe  | signo + 13 dígitos, con los 2 últimos como decimales: `+0000000150000` = 1.500,00 |
| 62    | 1     | Tipo     | `C` / `D` |

Se graba en la misma codificación que la entrada.

## Qué hace cada archivo

### `main.go`: punto de entrada
- `main()`:
  1. Lee los parámetros.
  2. Configura el log con fecha y hora.
  3. Valida los parámetros: que `-fecha` esté informada y sea una fecha válida, la codificación y
     las líneas por página. Si alguno es inválido: F009.
  4. Llama a `procesar()`.
  5. Escribe en el log los contadores y termina con RC=0.
- `terminarConError()`: escribe el error grave en el log y termina con RC=200.

### `proceso.go`: el proceso completo
- `leerEntrada()` es la **etapa 1**:
  - Abre el archivo y valida que la primera línea sea el header.
  - Junta los detalles en memoria con su número de línea e ignora las líneas en blanco.
  - Detecta el trailer, rechaza el archivo si hay registros después del trailer y controla que la
    cantidad coincida.
- `validar()` es la **etapa 2**:
  - Valida cada detalle con `ParsearRegistro()`.
  - Rechaza con E016 los movimientos con fecha posterior a la fecha de proceso.
  - Si no se ordena, aplica además el control de secuencia (E014).
- `aceptadosEnOrden()` separa los aceptados y, si corresponde, los ordena por sucursal con un
  ordenamiento estable.
- `procesar()` coordina las tres etapas y hace la **etapa 3**:
  - Crea las salidas temporales.
  - Graba los errores y el CSV.
  - Arma el listado con el corte de control y graba `aceptados.txt`.
  - Al final confirma todas las salidas. Si algo falla, las descarta.
- `filaAceptado()` y `filaRechazado()` arman las filas del CSV.

### `registro.go`: registro de detalle
- `Campo{Desde, Largo}` describe la posición de cada campo. `campo.De(linea)` lo extrae.
- `Registro` es el registro ya convertido: números como enteros, la fecha como fecha y el importe
  en centavos.
- `ParsearRegistro()` separa los campos, aplica las validaciones de los tres niveles y devuelve
  todos los errores encontrados.
- `CamposCrudos()` devuelve los campos tal como vienen. Se usa para mostrar los rechazados en el CSV.
- `ImporteConSigno()` hace que las devoluciones resten. `DescripcionTipo()` devuelve el texto del
  tipo para el listado.
- `FormatoSalida()` arma el registro de 62 posiciones de `aceptados.txt`.

### `control.go`: header y trailer
- **Diseño:** define las posiciones del header y del trailer.
- **`ParsearHeader()`:** valida que empiece con `HDR`, que mida 60 caracteres y que la fecha de
  proceso sea válida.
- **`EsTrailer()` y `ParsearTrailer()`:** reconocen y validan el trailer.

### `errores.go`: catálogo de errores
- **Constantes y mapa `catalogo`:** cada código con su mensaje (código → mensaje).
- **`ErrorValidacion`:** el error con código, mensaje y detalle.
- **`nuevoError()`:** crea un error a partir del catálogo.
- **`Texto()` y `Error()`:** lo devuelven como texto, sin código o con código.
- **`imprimirCatalogo()`:** muestra la lista completa (parámetro `-catalogo`).

### `importe.go`: importes
- `Importe` guarda el valor en **centavos** dentro de un entero (`1500,00` → `150000`). No se usan
  números de punto flotante porque redondean mal el dinero.
- `ParsearImporte()` convierte el texto con coma decimal a centavos. Acepta signo y rechaza
  importes sin coma, con punto de miles o con una cantidad de decimales distinta de 2.
- `Editado()` da formato para el listado, con punto de miles: `1.234.567,89`.
- `Plano()` da formato para el CSV, sin punto de miles: `1234567,89`. Excel lo toma como número.
- `esNumerico()` indica si un texto tiene solo dígitos.

### `listado.go`: el listado
- `Listado` lleva el **contador de líneas** de la página actual y el **número de página**.
- `controlarSalto(n)` pasa a una página nueva si no entran `n` líneas más.
- `cabecera()` imprime los títulos de cada página y repite la sucursal si quedó partida.
- `InicioSucursal()`, `Detalle()`, `TotalSucursal()` y `TotalGeneral()` imprimen cada tipo de
  línea del listado.
- `Estadisticas` agrupa los contadores del proceso.

### `archivos.go`: lectura y grabación
- **Codificación:**
  - `decodificar()` convierte los bytes leídos a texto y `codificar()` hace lo inverso.
  - Si el archivo empieza con la marca BOM de UTF-8, se ignora.
- **`Lector`:** lee la entrada de a una línea y la numera.
- **`ArchivoSalida`:** graba en un temporal. `Confirmar()` lo vuelca a disco y lo renombra al
  nombre definitivo, y `Descartar()` lo borra.

### `doc.go`: documentación del código
No contiene código ejecutable. Es la descripción general del paquete, que se ve con `go doc`.

### `datos/entrada.txt`: datos de ejemplo
Header, 31 detalles y trailer. Incluye a propósito:
- errores de cada tipo,
- un registro con 6 errores juntos,
- un registro fuera de orden, que el programa ordena,
- un nombre con Ñ,
- un movimiento con fecha futura (15/12/2026), que se rechaza con E016 al correr con
  `-fecha 20261128`.

## Pruebas

```
go test -v
```

| Prueba | Qué controla |
|---|---|
| `TestParsearImporte` | Importes válidos y cada error de importe (E007 a E011) |
| `TestImporteEditadoYPlano` | Formatos del importe para el listado y para el CSV |
| `TestParsearRegistro` | Separación de campos, la Ñ, varios errores en un registro, largo incorrecto |
| `TestFormatoSalida` | Registro de `aceptados.txt` |
| `TestCatalogo` | Formato de los errores y que un código fuera del catálogo se detecte |
| `TestProcesoCorrecto` | Proceso completo: contadores, las 4 salidas, sin temporales, contenido del CSV |
| `TestOrdenar` | Ordenamiento estable de `aceptados.txt` y CSV en orden original |
| `TestSinOrdenarExigeSecuencia` | Con `-ordenar=false`, rechazo con E014 |
| `TestFechaFutura` | Rechazo con E016 de un movimiento posterior a la fecha de proceso, y que cambiando la fecha se acepte |
| `TestTrailerNoCoincide` | F007 y que no quede ninguna salida |
| `TestErroresDeArchivo` | Archivo vacío, sin header, sin trailer, registros después del trailer |
| `TestLatin1` | Lectura y grabación en Latin-1, y rechazo E015 si se lee con la codificación equivocada |

## Notas técnicas

- **Codificación:** el diseño se cuenta en **caracteres**, no en bytes. En UTF-8 la Ñ ocupa 2 bytes;
  el programa corta por caracteres, así que no corre las posiciones. Los archivos generados en otros
  sistemas suelen venir en Latin-1: en ese caso usá `-codificacion latin1`.
- **Fines de línea:** se aceptan tanto `\n` como `\r\n`.
- **Salto de página:** el carácter `\f` puede verse como un símbolo raro en algunos editores. Es el
  salto de página que interpretan las impresoras.
- **Importes:** se guardan en centavos dentro de un entero, por lo que las sumas son exactas.

## Flujo de trabajo con Git

- `main` es la rama estable: siempre compila y pasa los tests.
- Cada cambio se hace en una rama corta que sale de `main`, con un prefijo según el tipo: `feat/`, `fix/`, `docs/` o `chore/`.
- Los commits son chicos y describen qué cambia y por qué (por ejemplo, `fix: redondeo de importes negativos`).
- Se abre un Pull Request contra `main`. GitHub Actions corre `gofmt`, `go vet`, los tests con `-race` y el build. Se mergea solo con el CI en verde.

```bash
git switch main && git pull
git switch -c feat/mi-cambio
# cambios + tests; antes de subir, lo mismo que corre el CI:
gofmt -l .          # no tiene que listar nada
go vet ./...
go test -race ./...
git add -A && git commit -m "feat: descripción del cambio"
git push -u origin feat/mi-cambio
gh pr create --fill
```

<!-- portfolio:start -->

---

### Más proyectos

Este repo forma parte de mi portfolio de **Go, Cloud (GCP), Python e IA aplicada a la modernización mainframe**.

| Proyecto | Qué hace | Stack |
|---|---|---|
| [legacy2go-ai](https://github.com/facundogirardi/legacy2go-ai) | Traduce Natural, COBOL y JCL a Go idiomático usando Claude | Go · IA |
| [mainframe-mcp](https://github.com/facundogirardi/mainframe-mcp) | Servidor MCP para que agentes de IA analicen JCL de z/OS | Python · MCP |
| [recordlayout-web](https://github.com/facundogirardi/recordlayout-web) | Diseños de registro COBOL/Natural en la web ([demo](https://recordlayout-web-copognmqpa-uc.a.run.app/#ejemplo=MOVIM.cbl)) | Go · TypeScript · Cloud Run |
| [recordlayout](https://github.com/facundogirardi/recordlayout) | CLI de diseños de registro a JSON/CSV con totales | Go |
| [gcp-mainframe-ingest](https://github.com/facundogirardi/gcp-mainframe-ingest) | Pipeline serverless GCS → Eventarc → Cloud Run → BigQuery con Terraform | Go · GCP |
| [go-scraper](https://github.com/facundogirardi/go-scraper) | Crawler concurrente con CLI y versión web en tiempo real ([demo](https://go-scraper-web-copognmqpa-uc.a.run.app)) | Go · TypeScript · Cloud Run |
| [mfconv](https://github.com/facundogirardi/mfconv) | Conversor de archivos mainframe (EBCDIC, COMP-3) a CSV/JSONL | Rust |
| [go-para-natural](https://github.com/facundogirardi/go-para-natural) | Curso de Go para programadores Natural/ADABAS | Go |

[Perfil de GitHub](https://github.com/facundogirardi) · [CV](https://storage.googleapis.com/cv-facundo-2026/CV-Facundo-Girardi.pdf) · [LinkedIn](https://www.linkedin.com/in/facundo-girardi/)
<!-- portfolio:end -->
