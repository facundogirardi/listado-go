# listado-go

Programa batch de ejemplo en Go, del estilo de los que se escriben en COBOL o en Natural/Adabas.

1. **Lee** un archivo plano de ancho fijo (`datos/entrada.txt`) con header, detalles y trailer.
2. **Controla el archivo**: tiene que tener header y trailer, y la cantidad del trailer tiene que
   coincidir con lo leído.
3. **Valida** cada registro (formato, reglas de negocio y secuencia). Cada error tiene un
   **código unificado**.
4. **Graba cuatro salidas** en `salida/`:

| Archivo           | Contenido                                                                 |
|-------------------|---------------------------------------------------------------------------|
| `listado.txt`     | Listado de **aceptados** con cabecera, salto de hoja, subtotal por sucursal, total general y resumen de errores por código |
| `aceptados.txt`   | Los aceptados regrabados en ancho fijo, para el proceso siguiente          |
| `errores.txt`     | Los rechazados: línea original y todos sus errores, con código             |
| `operaciones.csv` | **Todas** las operaciones, aceptadas y rechazadas. Las rechazadas llevan código y mensaje de error. Se abre con Excel |

## Cómo se ejecuta

```
go run .                              # valores por defecto
go run . -lineas 30                   # 30 líneas por hoja (mínimo 15)
go run . -entrada otro.txt -salida out
go run . -codificacion latin1         # entrada en Latin-1 (archivos de host)
go run . -catalogo                    # lista los códigos de error
go test -v                            # corre las pruebas automáticas
go doc -all                           # muestra la documentación del código
```

### Códigos de retorno (RC)

| RC | Significado |
|----|-------------|
| 0   | Proceso correcto, **haya o no registros rechazados** (errores `E0xx`). Los rechazos quedan informados en `errores.txt`, `operaciones.csv`, el listado y el log |
| 200 | Error grave (errores `F0xx`): se rechaza el archivo. **No se genera ninguna salida** |

> `go run` informa `exit status 200` pero hacia afuera siempre devuelve 1. Para ver el RC real
> compilá y ejecutá el programa: `go build -o listado.exe .` y después `.\listado.exe`
> y `echo $LASTEXITCODE`.

### Log

El programa escribe por pantalla un log con fecha y hora. Es lo que queda en el spool del
planificador:

```
2026/11/28 13:38:15 INICIO programa LISTADO
2026/11/28 13:38:15 PARAMETROS entrada=datos/entrada.txt salida=salida lineas=20 codificacion=utf8
2026/11/28 13:38:15 HEADER fecha de proceso 28/11/2026
2026/11/28 13:38:15 TRAILER control OK: 30 registros
2026/11/28 13:38:15 LEIDOS=30 ACEPTADOS=20 RECHAZADOS=10 TOTAL ACEPTADOS=1.266.830,52
2026/11/28 13:38:15 AVISO hubo 10 registros rechazados (ver errores.txt / operaciones.csv)
2026/11/28 13:38:15 FIN RC=0
```

## Catálogo de errores

Todos los errores salen de un catálogo único ([errores.go](errores.go)). El mismo código aparece
en `errores.txt`, en `operaciones.csv`, en el resumen del listado y en el log.

**E0xx: se rechaza el registro y el proceso sigue (termina con RC=0)**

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
| E009 | importe con parte entera inválida |
| E010 | importe sin 2 decimales |
| E011 | importe fuera de rango |
| E012 | importe debe ser mayor a cero |
| E013 | tipo de movimiento inválido (se espera C o D) |
| E014 | registro fuera de secuencia por sucursal |
| E015 | caracteres inválidos para la codificación indicada |

**F0xx: error grave, se rechaza el archivo completo (RC=200)**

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
| F009 | parámetro inválido |

Cada error tiene tres partes: **código** (fijo), **mensaje** (fijo, del catálogo) y **detalle**
(el dato concreto de ese caso). Por ejemplo: `E006 fecha invalida: "20261340"`.

Para agregar un error nuevo: definí la constante, agregá el mensaje en `catalogo` y usalo con
`nuevoError(Codigo, "detalle")`. Si usás un código que no está en el catálogo, el programa se
detiene (panic) para que lo corrijas.

## Flujo del programa

```
OPEN entrada y salidas (en archivos .tmp)
  │
READ header ── inválido ──► F003/F004, RC=200, se borran los .tmp
  │
  ├─► READ detalle ──► ¿fin de archivo? ── sí ──► ¿trailer OK? ── no ──► F005/F007, RC=200
  │        │ no                                       │ sí
  │        ├── ¿es TRL? ──► guardar trailer           ▼
  │        ▼                               último subtotal, total general,
  │   separar campos + validar             resumen de errores, CLOSE:
  │        │                               renombrar .tmp ──► RC=0
  │   ┌────┴──────────┐
  │ rechazado       aceptado
  │   │               │
  │ errores.txt     ¿cambió la sucursal? ── sí ──► subtotal de la anterior + título de la nueva
  │ operaciones.csv   │
  │                 detalle al listado, aceptados.txt, operaciones.csv, acumular
  │   │               │
  └───┴───────────────┘
```

## Qué hace cada archivo

### `doc.go`: documentación general
No contiene código ejecutable. Es el comentario del paquete: qué hace el programa, los RC, el
flujo y la lista de archivos. Lo muestra `go doc`.

### `main.go`: programa principal
Equivale a la PROCEDURE DIVISION.
- `main()` lee los parámetros, inicia el log, valida los parámetros (F009), llama a `procesar` y
  termina con RC 0 (aunque haya rechazos) o RC 200 (error grave).
- `procesar()` hace todo el proceso:
  1. **Apertura:** abre la entrada y crea las 4 salidas como temporales `.tmp`.
  2. **Header:** el primer registro tiene que ser un header válido, con la fecha de proceso.
  3. **Ciclo de detalles:** lee de a una línea hasta el fin de archivo. Saltea las líneas en blanco
     y aparta el trailer.
  4. **Validación:** llama a `ParsearRegistro` y además controla la **secuencia** por sucursal.
  5. **Rechazo:** lo graba en `errores.txt` y en el CSV, y cuenta cada código de error.
  6. **Corte de control:** si cambia la sucursal, imprime el subtotal de la anterior.
  7. **Aceptado:** imprime el detalle, acumula y lo graba en `aceptados.txt` y en el CSV.
  8. **Trailer:** controla que exista y que la cantidad coincida.
  9. **Cierre:** imprime los totales y confirma las salidas (renombra los `.tmp`). Si hubo un
     error de archivo en cualquier punto, los `.tmp` se borran.

### `registro.go`: diseño de detalle y validaciones
Equivale al copybook más los párrafos de validación.
- `Campo{Desde, Largo}` describe dónde está cada campo. `campo.De(linea)` lo recorta por
  **caracteres**, no por bytes, para que la Ñ no corra las posiciones.
- `ParsearRegistro(linea)` valida en tres niveles:
  1. **Estructura:** que el largo sea 60 (E001).
  2. **Formato:** campos numéricos, fecha, importe y tipo (E002 a E011, E013).
  3. **Negocio:** que el importe sea mayor a cero (E012).

  Devuelve **todos** los errores del registro, cada uno con su código.
- `CamposCrudos(linea)` devuelve los campos tal como vienen. Se usa para mostrar los rechazados
  en el CSV.
- `FormatoSalida()` arma el registro de 62 posiciones para `aceptados.txt`.

### `control.go`: header y trailer
Diseño y validación de los registros de control. El header trae la fecha de proceso, que se
imprime en el listado. El trailer trae la cantidad de detalles. Si algo no cierra, se rechaza el
archivo entero: puede haberse cortado la transmisión o ser el archivo equivocado.

### `errores.go`: catálogo unificado
Las constantes con los códigos, el mapa `catalogo` (código → mensaje), el tipo `ErrorValidacion`
y `imprimirCatalogo` (para `-catalogo`).

### `importe.go`: manejo de importes
- `type Importe int64` guarda **centavos**. `1500,00` se guarda como `150000`. Es el decimal
  implícito de `PIC S9(11)V99`. No se usa `float64` porque redondea mal el dinero.
- `ParsearImporte(texto)` convierte `"   1500,00"` a `150000`. Si falla, devuelve E007 a E011.
- `Editado()`: `1.234.567,89`, para el listado (como una máscara de edición).
- `Plano()`: `1234567,89`, sin puntos de miles, para el CSV. Excel lo toma como número.

### `listado.go`: el reporte impreso
- Lleva el **contador de líneas** y el **número de hoja**. Arranca con la hoja "llena"
  (`MOVE 99 TO WS-LINEAS`) para que lo primero que se imprime sea la cabecera.
- `controlarSalto(n)` salta de hoja si no entran `n` líneas. Así los subtotales, el total y la
  tabla de errores no quedan partidos entre dos hojas.
- La cabecera muestra la fecha de **proceso** (del header) y la de **emisión** (cuándo se corrió).
- Al final imprime el total de aceptados, los contadores y el **resumen de errores por código**.

### `archivos.go`: lectura y grabación
- **Codificación:** `utf8` (por defecto) o `latin1`. En Latin-1 cada carácter ocupa 1 byte, como
  en los archivos que vienen de host. Si el archivo empieza con BOM (lo agregan el Bloc de notas
  o PowerShell), se ignora.
- `Lector` lee de a una línea, la numera y la convierte a texto.
- `ArchivoSalida` graba en `nombre.tmp`. `Confirmar()` lo renombra al nombre final y
  `Descartar()` lo borra. Así nunca quedan salidas a medias, y las de una corrida anterior buena
  no se pisan.

### `importe_test.go` y `proceso_test.go`: pruebas automáticas
Se corren con `go test -v`. Prueban importes, la edición, la separación de campos (incluida la Ñ),
el catálogo y el proceso completo:
- archivo correcto,
- trailer con otra cantidad (y que no quede ninguna salida),
- archivo vacío, sin header, sin trailer y con registros después del trailer,
- Latin-1 contra UTF-8.

### `datos/entrada.txt`: datos de prueba
Header, 30 detalles (10 con errores a propósito, uno con 6 errores juntos y uno con Ñ) y trailer.

## Diseños de registro

### Header (60 posiciones)

| Pos.  | Largo | Campo            | Formato   |
|-------|-------|------------------|-----------|
| 01-03 | 3     | Tipo de registro | `HDR`     |
| 04-11 | 8     | Fecha de proceso | AAAAMMDD  |
| 12-60 | 49    | Filler           | espacios  |

### Detalle (60 posiciones)

| Pos.  | Largo | Campo    | Formato                                 |
|-------|-------|----------|-----------------------------------------|
| 01-06 | 6     | Legajo   | numérico                                |
| 07-36 | 30    | Nombre   | alfanumérico                            |
| 37-39 | 3     | Sucursal | numérico                                |
| 40-47 | 8     | Fecha    | AAAAMMDD                                |
| 48-59 | 12    | Importe  | coma decimal, alineado a derecha: `     1500,00` |
| 60    | 1     | Tipo     | `C` cobro / `D` devolución (resta)      |

### Trailer (60 posiciones)

| Pos.  | Largo | Campo            | Formato                                 |
|-------|-------|------------------|-----------------------------------------|
| 01-03 | 3     | Tipo de registro | `TRL`                                   |
| 04-12 | 9     | Cantidad         | cantidad de detalles (sin header ni trailer) |
| 13-60 | 48    | Filler           | espacios                                |

### `aceptados.txt` (62 posiciones)

Igual al detalle, salvo el importe: 14 posiciones (48-61) con signo y **decimal implícito**
(`+0000000150000` = 1.500,00), como un `PIC S9(11)V99 SIGN LEADING SEPARATE`. Se graba en la
misma codificación que la entrada.

### `operaciones.csv`

Separador `;` (la coma es el decimal). UTF-8 con BOM, para que Excel muestre bien la Ñ. Una fila
por operación:

```
linea;estado;legajo;nombre;sucursal;fecha;tipo;importe;codigo_error;mensaje_error
2;ACEPTADO;000101;PEREZ JUAN;001;01/11/2026;C;1500,00;;
4;RECHAZADO;00A103;LOPEZ MARIA;001;20261103;C;300,00;E002;"legajo no numerico: ""00A103"""
```

- En los **aceptados**, los campos van ya formateados: fecha dd/mm/aaaa y el importe con signo
  (las devoluciones en negativo).
- En los **rechazados**, los campos van tal como vinieron, porque pueden ser inválidos. Si el
  registro tiene varios errores, los códigos y los mensajes van separados por ` | `
  (ejemplo: `E002 | E004`).

## Equivalencias con COBOL / Natural

| COBOL / Natural                     | En Go                                                      |
|-------------------------------------|------------------------------------------------------------|
| `OPEN INPUT` / `OPEN OUTPUT`        | `os.Open` / `CrearSalida`                                  |
| `READ ... AT END`                   | `lector.Leer()` hasta `io.EOF`                             |
| `WRITE REG-SALIDA`                  | `salAceptados.Write(...)`                                  |
| `CLOSE`                             | `Confirmar()` (Flush + Close + rename)                     |
| Copybook / `FILLER` / substring     | `Campo{Desde, Largo}` y `campo.De(linea)`                  |
| `IF CAMPO IS NUMERIC`               | `esNumerico(s)`                                            |
| `PIC S9(11)V99` / `N11.2`           | `type Importe int64` (centavos)                            |
| Máscara de edición `ZZZ.ZZ9,99-`    | `Importe.Editado()`                                        |
| Tabla de mensajes de error          | `catalogo` en `errores.go`                                 |
| `MOVE 99 TO WS-LINEAS`              | `linea: lineasPorHoja` en `NuevoListado`                   |
| `AFTER ADVANCING PAGE` / `NEWPAGE`  | se escribe `\f` (form feed) antes de cada hoja nueva       |
| Corte de control (`AT BREAK`)       | comparar `reg.Sucursal != sucAnterior` en `main.go`        |
| `RETURN-CODE` / `TERMINATE nn`      | `os.Exit(rc)`                                              |
| `DISPLAY` al spool                  | `log.Printf(...)`                                          |

## Ideas para practicar

- Agregar al trailer la **suma de importes** y controlarla igual que la cantidad.
- Forzar hoja nueva en cada sucursal, o agregar un segundo nivel de corte (sucursal + mes).
- Agregar un error nuevo al catálogo, por ejemplo "fecha futura" o "importe mayor a un tope".
- Leer los parámetros desde un archivo de configuración.
