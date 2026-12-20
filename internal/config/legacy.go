// legacy 兼容旧版自动生成的配置：忽略已移除的监听地址和检索权重字段。
package config

import "go.yaml.in/yaml/v3"

// dropLegacyFields 删除旧版配置中的 http_addr 与 retrieval.weights；其余未知字段仍交给严格解析拒绝。
func dropLegacyFields(data []byte) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return data, nil
	}
	if len(root.Content) == 0 {
		return data, nil
	}
	doc := root.Content[0]
	if doc.Kind != yaml.MappingNode {
		return data, nil
	}
	changed := false
	for i := 0; i+1 < len(doc.Content); i += 2 {
		key, value := doc.Content[i], doc.Content[i+1]
		switch key.Value {
		case "http_addr":
			doc.Content = append(doc.Content[:i], doc.Content[i+2:]...)
			i -= 2
			changed = true
		case "retrieval":
			if value.Kind == yaml.MappingNode {
				for j := 0; j+1 < len(value.Content); j += 2 {
					if value.Content[j].Value == "weights" {
						value.Content = append(value.Content[:j], value.Content[j+2:]...)
						j -= 2
						changed = true
					}
				}
			}
		}
	}
	if !changed {
		return data, nil
	}
	return yaml.Marshal(&root)
}
