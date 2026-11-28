package main

// Lectura y grabacion de archivos.
//
//   - Lector: lee la entrada de a una linea, la numera y la convierte de su
//     codificacion (UTF-8 o Latin-1) a texto de Go.
//   - ArchivoSalida: graba en un archivo TEMPORAL (nombre.tmp) y recien al
//     final, si todo salio bien, lo renombra al nombre definitivo. Si el
//     proceso falla, el temporal se borra. Asi nunca quedan salidas a medias
//     y, si habia salidas de una corrida anterior buena, no se pisan.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// ---------------------------------------------------------------------
// CODIFICACION
//
// Un archivo de texto son bytes. La "codificacion" dice como esos bytes se
// convierten en letras:
//   - Latin-1 (ISO-8859-1): 1 byte = 1 caracter. Es lo tipico de archivos
//     que vienen de host (ya convertidos desde EBCDIC) o de sistemas viejos.
//   - UTF-8: las letras comunes ocupan 1 byte, pero la Ñ o una tilde ocupan 2.
//
// Como el layout se cuenta en CARACTERES, convertimos cada linea a texto y
// cortamos por caracteres (runas), no por bytes. Asi la Ñ no corre los campos.
// ---------------------------------------------------------------------

type Codificacion string

const (
	UTF8   Codificacion = "utf8"
	Latin1 Codificacion = "latin1"
)

var errCodificacion = errors.New("caracteres invalidos")

func ParsearCodificacion(s string) (Codificacion, error) {
	switch c := Codificacion(strings.ToLower(s)); c {
	case UTF8, Latin1:
		return c, nil
	}
	return "", fmt.Errorf("codificacion %q no soportada (usar utf8 o latin1)", s)
}

// decodificar convierte los bytes de una linea a texto.
func decodificar(b []byte, cod Codificacion) (string, error) {
	if cod == Latin1 {
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c) // en Latin-1 el valor del byte ES el caracter
		}
		return string(r), nil
	}
	if !utf8.Valid(b) {
		return strings.ToValidUTF8(string(b), "?"),
			fmt.Errorf("%w: la linea no es UTF-8 (¿el archivo es Latin-1? probar -codificacion latin1)", errCodificacion)
	}
	return string(b), nil
}

// codificar hace lo inverso: texto de Go -> bytes en la codificacion pedida.
// En Latin-1 los caracteres que no existen se reemplazan por '?'.
func codificar(s string, cod Codificacion) []byte {
	if cod != Latin1 {
		return []byte(s)
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 255 {
			r = '?'
		}
		b = append(b, byte(r))
	}
	return b
}

// ---------------------------------------------------------------------
// LECTOR DE ENTRADA
// ---------------------------------------------------------------------

type Lector struct {
	sc       *bufio.Scanner
	cod      Codificacion
	NroLinea int // numero de la ultima linea leida (para informar errores)
}

func NuevoLector(r io.Reader, cod Codificacion) *Lector {
	return &Lector{sc: bufio.NewScanner(r), cod: cod}
}

// Leer devuelve la proxima linea ya convertida a texto (sin el fin de linea).
// Al terminar el archivo devuelve io.EOF (el "AT END" de COBOL).
// Si la linea tiene caracteres invalidos devuelve el texto igual, junto con
// un error errCodificacion, para que el que llama decida si rechazarla.
func (l *Lector) Leer() (string, error) {
	if !l.sc.Scan() {
		if err := l.sc.Err(); err != nil {
			return "", fmt.Errorf("error leyendo la entrada: %w", err)
		}
		return "", io.EOF
	}
	l.NroLinea++
	b := l.sc.Bytes()
	if l.NroLinea == 1 && l.cod == UTF8 {
		// Algunos programas de Windows (Bloc de notas, PowerShell) graban al
		// principio del archivo una "marca" UTF-8 invisible (BOM: EF BB BF).
		// Si no la sacamos, el header no empezaria con "HDR".
		b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	}
	return decodificar(b, l.cod)
}

// ---------------------------------------------------------------------
// ARCHIVO DE SALIDA CON TEMPORAL
// ---------------------------------------------------------------------

type ArchivoSalida struct {
	*bufio.Writer // escritura con buffer: Write, WriteString, Flush...

	ruta    string // nombre definitivo
	rutaTmp string // nombre mientras se esta grabando
	f       *os.File
}

func CrearSalida(ruta string) (*ArchivoSalida, error) {
	tmp := ruta + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return nil, fmt.Errorf("no se pudo crear %s: %w", tmp, err)
	}
	return &ArchivoSalida{Writer: bufio.NewWriter(f), ruta: ruta, rutaTmp: tmp, f: f}, nil
}

// Confirmar vuelca el buffer, cierra y renombra el temporal al nombre final.
func (a *ArchivoSalida) Confirmar() error {
	if err := a.Flush(); err != nil {
		a.f.Close()
		return fmt.Errorf("grabando %s: %w", a.rutaTmp, err)
	}
	if err := a.f.Close(); err != nil {
		return fmt.Errorf("cerrando %s: %w", a.rutaTmp, err)
	}
	return os.Rename(a.rutaTmp, a.ruta)
}

// Descartar cierra y borra el temporal (se usa cuando el proceso falla).
func (a *ArchivoSalida) Descartar() {
	a.f.Close()
	os.Remove(a.rutaTmp)
}
