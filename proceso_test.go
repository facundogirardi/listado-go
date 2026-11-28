package main

// Pruebas del proceso completo: arman un archivo de entrada en un directorio
// temporal, corren procesar() y revisan el resultado y las salidas.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func detalle(legajo, nombre, suc, fecha, importe, tipo string) string {
	return fmt.Sprintf("%-6s%-30s%-3s%-8s%12s%-1s", legajo, nombre, suc, fecha, importe, tipo)
}

func header() string          { return fmt.Sprintf("%-60s", "HDR20261128") }
func trailer(cant int) string { return fmt.Sprintf("%-60s", fmt.Sprintf("TRL%09d", cant)) }

// correr graba las lineas en un archivo temporal y ejecuta el proceso
// con los valores por defecto (ordenando por sucursal).
func correr(t *testing.T, contenido []byte, cod Codificacion) (Estadisticas, string, error) {
	t.Helper()
	return correrCon(t, contenido, cod, true)
}

func correrCon(t *testing.T, contenido []byte, cod Codificacion, ordenar bool) (Estadisticas, string, error) {
	t.Helper()
	dir := t.TempDir()
	ruta := filepath.Join(dir, "entrada.txt")
	if err := os.WriteFile(ruta, contenido, 0o644); err != nil {
		t.Fatal(err)
	}
	salida := filepath.Join(dir, "salida")
	est, err := procesar(ruta, salida, 20, cod, ordenar, fechaPrueba)
	return est, salida, err
}

// fechaPrueba es la fecha de proceso (-fecha) que usan las pruebas: 28/11/2026.
var fechaPrueba = time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

func TestFechaFutura(t *testing.T) {
	entrada := lineas(
		header(),
		detalle("000001", "HOY", "001", "20261128", "10,00", "C"),
		detalle("000002", "MANANA", "001", "20261129", "20,00", "C"),
		trailer(2),
	)

	// Con -fecha 28/11/2026: el movimiento del 29/11 es futuro y se rechaza.
	est, _, err := correr(t, entrada, UTF8)
	if err != nil {
		t.Fatal(err)
	}
	if est.Aceptados != 1 || est.RechazosPorCodigo[CodFechaFutura] != 1 {
		t.Errorf("se esperaba 1 aceptado y 1 %s: %+v", CodFechaFutura, est)
	}

	// Con -fecha 30/11/2026: ninguno es futuro.
	dir := t.TempDir()
	ruta := filepath.Join(dir, "entrada.txt")
	os.WriteFile(ruta, entrada, 0o644)
	fecha := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	est, err = procesar(ruta, filepath.Join(dir, "salida"), 20, UTF8, true, fecha)
	if err != nil || est.Aceptados != 2 {
		t.Errorf("con -fecha 20261130 se esperaban 2 aceptados: %v %+v", err, est)
	}
}

// Entrada desordenada: 002, 001, 002, 001.
var entradaDesordenada = lineas(
	header(),
	detalle("000201", "A", "002", "20261101", "10,00", "C"),
	detalle("000101", "B", "001", "20261101", "20,00", "C"),
	detalle("000202", "C", "002", "20261101", "30,00", "C"),
	detalle("000102", "D", "001", "20261101", "40,00", "C"),
	trailer(4),
)

func TestOrdenar(t *testing.T) {
	est, salida, err := correrCon(t, entradaDesordenada, UTF8, true)
	if err != nil {
		t.Fatal(err)
	}
	if est.Aceptados != 4 || est.Rechazados != 0 {
		t.Fatalf("ordenando no deberia haber rechazos: %+v", est)
	}

	// aceptados.txt sale por sucursal, respetando el orden original dentro
	// de cada una (orden estable): B, D (suc 001) y despues A, C (suc 002).
	b, _ := os.ReadFile(filepath.Join(salida, "aceptados.txt"))
	var legajos []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		legajos = append(legajos, l[:6])
	}
	if got := strings.Join(legajos, ","); got != "000101,000102,000201,000202" {
		t.Errorf("orden de aceptados.txt = %s", got)
	}

	// El CSV conserva el orden original del archivo (lineas 2, 3, 4, 5).
	csv, _ := os.ReadFile(filepath.Join(salida, "operaciones.csv"))
	filas := strings.Split(strings.TrimSpace(string(csv)), "\n")
	if !strings.HasPrefix(filas[1], "2;ACEPTADO;000201") || !strings.HasPrefix(filas[4], "5;ACEPTADO;000102") {
		t.Errorf("el CSV deberia estar en el orden original:\n%s", csv)
	}
}

func TestSinOrdenarExigeSecuencia(t *testing.T) {
	est, _, err := correrCon(t, entradaDesordenada, UTF8, false)
	if err != nil {
		t.Fatal(err)
	}
	// Se aceptan 000201 y 000202 (suc 002); 000101 y 000102 (suc 001) quedan
	// fuera de secuencia porque vienen despues de una 002.
	if est.Aceptados != 2 || est.RechazosPorCodigo[CodSecuencia] != 2 {
		t.Errorf("se esperaban 2 aceptados y 2 %s: %+v", CodSecuencia, est)
	}
}

func lineas(l ...string) []byte { return []byte(strings.Join(l, "\n") + "\n") }

// codigoDe devuelve el codigo de un error del catalogo ("" si no lo es).
func codigoDe(err error) string {
	var ev *ErrorValidacion
	if errors.As(err, &ev) {
		return ev.Codigo
	}
	return ""
}

func TestProcesoCorrecto(t *testing.T) {
	entrada := lineas(
		header(),
		detalle("000001", "UNO", "001", "20261101", "100,00", "C"),
		detalle("000002", "DOS", "001", "20261101", "30,00", "D"),
		detalle("00000X", "MALO", "002", "20261101", "10,00", "C"),
		trailer(3),
	)
	est, salida, err := correr(t, entrada, UTF8)
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if est.Leidos != 3 || est.Aceptados != 2 || est.Rechazados != 1 || est.TotalGeneral != 7000 {
		t.Errorf("estadisticas incorrectas: %+v", est)
	}
	if est.RechazosPorCodigo[CodLegajoNoNum] != 1 {
		t.Errorf("deberia contar 1 %s: %v", CodLegajoNoNum, est.RechazosPorCodigo)
	}

	// Existen las 4 salidas definitivas y no quedan temporales.
	for _, n := range []string{"listado.txt", "aceptados.txt", "errores.txt", "operaciones.csv"} {
		if _, err := os.Stat(filepath.Join(salida, n)); err != nil {
			t.Errorf("falta la salida %s", n)
		}
		if _, err := os.Stat(filepath.Join(salida, n+".tmp")); err == nil {
			t.Errorf("quedo el temporal %s.tmp", n)
		}
	}

	csv, _ := os.ReadFile(filepath.Join(salida, "operaciones.csv"))
	if !strings.Contains(string(csv), "RECHAZADO;00000X;MALO;002;20261101;C;10,00;E002;") {
		t.Errorf("el CSV no tiene el rechazo esperado:\n%s", csv)
	}
	if !strings.Contains(string(csv), "ACEPTADO;000002;DOS;001;01/11/2026;D;-30,00;;") {
		t.Errorf("el CSV no tiene el aceptado esperado:\n%s", csv)
	}
}

func TestTrailerNoCoincide(t *testing.T) {
	entrada := lineas(
		header(),
		detalle("000001", "UNO", "001", "20261101", "100,00", "C"),
		trailer(5),
	)
	_, salida, err := correr(t, entrada, UTF8)
	if codigoDe(err) != CodCantidadTrailer {
		t.Fatalf("se esperaba %s, se obtuvo %v", CodCantidadTrailer, err)
	}
	// Archivo rechazado: no debe quedar ninguna salida, ni definitiva ni temporal.
	archivos, _ := os.ReadDir(salida)
	if len(archivos) != 0 {
		t.Errorf("no deberian quedar salidas, hay %d", len(archivos))
	}
}

func TestErroresDeArchivo(t *testing.T) {
	casos := []struct {
		nombre  string
		entrada []byte
		codigo  string
	}{
		{"vacio", []byte{}, CodArchivoVacio},
		{"sin header", lineas(detalle("000001", "UNO", "001", "20261101", "100,00", "C"), trailer(1)), CodHeader},
		{"sin trailer", lineas(header(), detalle("000001", "UNO", "001", "20261101", "100,00", "C")), CodFaltaTrailer},
		{"datos despues del trailer", lineas(header(), trailer(0), detalle("000001", "UNO", "001", "20261101", "100,00", "C")), CodDespuesTrailer},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if _, _, err := correr(t, c.entrada, UTF8); codigoDe(err) != c.codigo {
				t.Errorf("se esperaba %s, se obtuvo %v", c.codigo, err)
			}
		})
	}
}

func TestLatin1(t *testing.T) {
	// En Latin-1 la Ñ es un solo byte: 0xD1.
	texto := lineas(
		header(),
		detalle("000001", "NUÑEZ", "001", "20261101", "100,00", "C"),
		trailer(1),
	)
	latin1 := codificar(string(texto), Latin1)

	// Leido como UTF-8 es invalido -> E015.
	est, _, err := correr(t, latin1, UTF8)
	if err != nil || est.RechazosPorCodigo[CodCodificacion] != 1 {
		t.Errorf("leido como UTF-8 deberia rechazarse con %s: %v %v", CodCodificacion, err, est.RechazosPorCodigo)
	}

	// Leido como Latin-1 es correcto, y aceptados.txt sale en Latin-1.
	est, salida, err := correr(t, latin1, Latin1)
	if err != nil || est.Aceptados != 1 {
		t.Fatalf("leido como Latin-1 deberia aceptarse: %v %+v", err, est)
	}
	b, _ := os.ReadFile(filepath.Join(salida, "aceptados.txt"))
	if !strings.Contains(string(b), "NU\xD1EZ") {
		t.Errorf("aceptados.txt deberia estar en Latin-1: %q", b)
	}
}
