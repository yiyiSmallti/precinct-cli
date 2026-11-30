package main

import (
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

func universal(output, arm64, amd64 string) error {
	type slice struct {
		path string
		cpu  macho.Cpu
		file *os.File
	}
	slices := []slice{{path: arm64, cpu: macho.CpuArm64}, {path: amd64, cpu: macho.CpuAmd64}}

	// FAT_MAGIC is followed by a slice count and five 32-bit words per slice.
	// Page-align each original Mach-O image to keep its code signature usable.
	const alignmentPower = 14
	const alignment = 1 << alignmentPower
	header := []uint32{macho.MagicFat, uint32(len(slices))}
	offset := uint64(8 + 20*len(slices))
	for i := range slices {
		s := &slices[i]
		file, err := os.Open(s.path)
		if err != nil {
			return err
		}
		defer file.Close()
		s.file = file

		thin, err := macho.NewFile(file)
		if err != nil {
			return fmt.Errorf("read %s: %w", s.path, err)
		}
		if thin.Magic != macho.Magic64 || thin.Cpu != s.cpu || thin.Type != macho.TypeExec {
			return fmt.Errorf("%s must be a 64-bit %s Mach-O executable", s.path, s.cpu)
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		size := uint64(info.Size())
		offset = (offset + alignment - 1) &^ (alignment - 1)
		if offset+size > math.MaxUint32 {
			return fmt.Errorf("universal executable exceeds the 32-bit Mach-O fat layout")
		}
		header = append(header, uint32(thin.Cpu), thin.SubCpu, uint32(offset), uint32(size), alignmentPower)
		offset += size
	}

	return writeOutput(output, 0o755, func(out *os.File) error {
		if err := binary.Write(out, binary.BigEndian, header); err != nil {
			return err
		}
		for i, s := range slices {
			entry := header[2+5*i:]
			if _, err := out.Seek(int64(entry[2]), io.SeekStart); err != nil {
				return err
			}
			if _, err := io.CopyN(out, s.file, int64(entry[3])); err != nil {
				return err
			}
		}
		return nil
	})
}
