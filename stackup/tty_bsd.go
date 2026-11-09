// AI-generated. See PROMPT.md for the prompts and model used.

//go:build darwin || freebsd || netbsd || openbsd

package main

import "syscall"

const ioctlGetTermios = syscall.TIOCGETA
