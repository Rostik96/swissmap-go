package main

import "fmt"

type pair struct {
	key   string
	value int
}

type pairs []pair

func (p pairs) Range(yield func(string, int) bool) {
	for _, item := range p {
		fmt.Printf("Range вызывает yield(%q, %d)\n", item.key, item.value)
		keepGoing := yield(item.key, item.value)
		fmt.Println("yield вернул", keepGoing)
	}
}

func main() {
	p := pairs{{"один", 1}, {"два", 2}, {"три", 3}}
	defer func() {
		if err := recover(); err != nil {
			fmt.Println("GG WP", err)
		}
	}()
	for key, value := range p.Range {
		fmt.Println("  Тело цикла получило", key, value)
		if value == 2 {
			break
		}
	}
}
