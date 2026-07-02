package redis

import (
	"fmt"
)

// Centralized cache key generator to enforce namespaces consistency
func KeyDocument(id string) string {
	return fmt.Sprintf("cb:documents:%s", id)
}

func KeyGraph(entity string) string {
	return fmt.Sprintf("cb:graph:%s", entity)
}

func KeySearch(query string) string {
	return fmt.Sprintf("cb:search:%s", query)
}

func KeyAI(hash string) string {
	return fmt.Sprintf("cb:ai:%s", hash)
}

func KeyJob(id string) string {
	return fmt.Sprintf("cb:jobs:%s", id)
}

func KeyConfig(key string) string {
	return fmt.Sprintf("cb:config:%s", key)
}
