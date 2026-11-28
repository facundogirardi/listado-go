package main

// Pruebas automaticas. Se corren con:  go test -v
//
// Ademas de controlar que el codigo funcione, sirven de documentacion:
// cada caso muestra un ejemplo concreto de entrada y del resultado esperado.

import "testing"

func TestParsearImporte(t *testing.T) {
	casos := []struct {
		texto    string
		esperado Importe // en centavos
		codigo   string  // codigo de error esperado ("" = debe ser valido)
	}{
		{"     1500,00", 150000, ""},
		{"0,99", 99, ""},
		{"-50,00", -5000, ""},
		{"+10,05", 1005, ""},
		{"", 0, CodImporteVacio},
		{"1500", 0, CodImporteSinComa},
		{"12.345,60", 0, CodImporteEntero}, // no se acepta punto de miles
		{"1800,5", 0, CodImporteDecimal},   // un solo decimal
		{"99999999999999999999,00", 0, CodImporteRango},
	}

	for _, c := range casos {
		valor, err := ParsearImporte(c.texto)
		if c.codigo != "" {
			if err == nil || err.Codigo != c.codigo {
				t.Errorf("ParsearImporte(%q): se esperaba error %s, se obtuvo %v", c.texto, c.codigo, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParsearImporte(%q) fallo: %v", c.texto, err)
		} else if valor != c.esperado {
			t.Errorf("ParsearImporte(%q) = %d, se esperaba %d", c.texto, valor, c.esperado)
		}
	}
}

func TestImporteEditadoYPlano(t *testing.T) {
	casos := []struct {
		valor          Importe
		editado, plano string
	}{
		{0, "0,00", "0,00"},
		{5, "0,05", "0,05"},
		{150000, "1.500,00", "1500,00"},
		{123456789, "1.234.567,89", "1234567,89"},
		{-7525, "-75,25", "-75,25"},
	}
	for _, c := range casos {
		if got := c.valor.Editado(); got != c.editado {
			t.Errorf("Importe(%d).Editado() = %q, se esperaba %q", c.valor, got, c.editado)
		}
		if got := c.valor.Plano(); got != c.plano {
			t.Errorf("Importe(%d).Plano() = %q, se esperaba %q", c.valor, got, c.plano)
		}
	}
}

func TestParsearRegistro(t *testing.T) {
	valido := "000101PEREZ JUAN                    00120261101     1500,00C"
	r, errs := ParsearRegistro(valido)
	if len(errs) > 0 {
		t.Fatalf("registro valido rechazado: %v", errs)
	}
	if r.Legajo != 101 || r.Nombre != "PEREZ JUAN" || r.Sucursal != 1 || r.Importe != 150000 || r.Tipo != 'C' {
		t.Errorf("campos mal separados: %+v", r)
	}

	// La Ñ en UTF-8 ocupa 2 bytes pero cuenta como 1 posicion.
	conEnie := "000308NUÑEZ GABRIEL                 00320261127      330,30C"
	if r, errs := ParsearRegistro(conEnie); len(errs) > 0 || r.Nombre != "NUÑEZ GABRIEL" {
		t.Errorf("registro con Ñ: nombre %q, errores %v", r.Nombre, errs)
	}

	// Un registro con muchos errores debe informarlos todos, con su codigo.
	malo := "ABC                                 01A2026             abcZ"
	_, errs = ParsearRegistro(malo)
	esperados := []string{CodLegajoNoNum, CodNombreVacio, CodSucursalNoNum, CodFechaInvalida, CodImporteSinComa, CodTipoInvalido}
	if len(errs) != len(esperados) {
		t.Fatalf("se esperaban %d errores, hubo %d: %v", len(esperados), len(errs), errs)
	}
	for i, e := range errs {
		if e.Codigo != esperados[i] {
			t.Errorf("error %d: codigo %s, se esperaba %s", i, e.Codigo, esperados[i])
		}
	}

	// Largo incorrecto: se rechaza sin mirar los campos.
	_, errs = ParsearRegistro("000399ROMERO LUIS")
	if len(errs) != 1 || errs[0].Codigo != CodLargoRegistro {
		t.Errorf("se esperaba solo %s, hubo: %v", CodLargoRegistro, errs)
	}
}

func TestFormatoSalida(t *testing.T) {
	r, _ := ParsearRegistro("000104FERNANDEZ JORGE               00120261104       75,25D")
	esperado := "000104FERNANDEZ JORGE               00120261104+0000000007525D"
	if got := r.FormatoSalida(); got != esperado {
		t.Errorf("FormatoSalida()\n got: %q\nwant: %q", got, esperado)
	}
	if len(r.FormatoSalida()) != 62 {
		t.Errorf("el registro de salida debe medir 62, mide %d", len(r.FormatoSalida()))
	}
}

func TestCatalogo(t *testing.T) {
	e := nuevoError(CodFechaInvalida, "%q", "20261340")
	if e.Error() != `E006 fecha invalida: "20261340"` {
		t.Errorf("Error() = %q", e.Error())
	}

	defer func() {
		if recover() == nil {
			t.Error("un codigo fuera del catalogo deberia provocar panic")
		}
	}()
	nuevoError("X999", "")
}
