package main

/*
#include <stdlib.h>
*/
import "C"

var onCapture func(title, notes, kind string) error

// goCapture saves an idea from the native capture panel; a non-nil result is the error text, freed by the caller.
//
//export goCapture
func goCapture(title, notes, kind *C.char) *C.char {
	if err := onCapture(C.GoString(title), C.GoString(notes), C.GoString(kind)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}
