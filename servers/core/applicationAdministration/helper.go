package applicationAdministration

import (
	"fmt"

	"github.com/prompt-edu/prompt/servers/core/applicationAdministration/applicationDTO"
	"github.com/prompt-edu/prompt/servers/core/meta"
)

func metaToScoresArray(metaData meta.MetaData) ([]applicationDTO.AdditionalScore, error) {
	var scores []applicationDTO.AdditionalScore

	oldScores, ok := metaData["additionalScores"]
	if ok && oldScores != nil {
		// Assert that oldScores is a slice of interface{}
		oldScoresArray, ok := oldScores.([]interface{})
		if !ok {
			return nil, fmt.Errorf("could not update additional scores: expected []interface{}, got: %v", oldScores)
		}

		// For each element in oldScoresArray, we expect a map with "key" and "name" fields
		for _, scoreItem := range oldScoresArray {
			scoreMap, ok := scoreItem.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("could not update additional scores: expected map[string]interface{}, got: %v", scoreItem)
			}

			// Get "key" field
			keyVal, keyFound := scoreMap["key"]
			if !keyFound {
				return nil, fmt.Errorf("could not update additional scores: missing 'key' in score map: %v", scoreMap)
			}
			keyStr, ok := keyVal.(string)
			if !ok {
				return nil, fmt.Errorf("could not update additional scores: expected string for 'key', got: %v", keyVal)
			}

			// Get "name" field
			nameVal, nameFound := scoreMap["name"]
			if !nameFound {
				return nil, fmt.Errorf("could not update additional scores: missing 'name' in score map: %v", scoreMap)
			}
			nameStr, ok := nameVal.(string)
			if !ok {
				return nil, fmt.Errorf("could not update additional scores: expected string for 'name', got: %v", nameVal)
			}

			// Append to our scores slice
			scores = append(scores, applicationDTO.AdditionalScore{
				Key:  keyStr,
				Name: nameStr,
			})
		}
	}

	return scores, nil
}

func addScoreName(oldMetaData meta.MetaData, newName, newKey string) ([]byte, error) {
	var newScoreNamesArray []applicationDTO.AdditionalScore

	newScoreNamesArray, err := metaToScoresArray(oldMetaData)
	if err != nil {
		return nil, err
	}

	keyExists := false
	for i := range newScoreNamesArray {
		if newScoreNamesArray[i].Key == newKey {
			keyExists = true
			newScoreNamesArray[i].Name = newName
			break
		}
	}

	if !keyExists {
		newAdditionalScore := applicationDTO.AdditionalScore{
			Key:  newKey,
			Name: newName,
		}
		newScoreNamesArray = append(newScoreNamesArray, newAdditionalScore)
	}

	metaDataUpdate := meta.MetaData{
		"additionalScores": newScoreNamesArray,
	}

	byteArray, err := metaDataUpdate.GetDBModel()
	if err != nil {
		return nil, fmt.Errorf("could not update additional scores: %w", err)
	}

	return byteArray, nil
}

func getScoreLevelSpecificationBytes() ([]byte, error) {
	scoreLevelSpecificationJson := meta.MetaData{}
	scoreLevelSpecificationJson["type"] = "string"
	scoreLevelSpecificationJson["enum"] = []string{"veryBad", "bad", "ok", "good", "veryGood"}
	return scoreLevelSpecificationJson.GetDBModel()
}
