package model

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"
)

// ActorInfo is the editable local record. ActorProfile represents a site observation.
type ActorInfo struct {
	RomanizedName string   `json:"romanized_name"`
	Kana          string   `json:"kana"`
	Birthday      string   `json:"birthday"`
	Birthplace    string   `json:"birthplace"`
	BloodType     string   `json:"blood_type"`
	Height        *float64 `json:"height_cm"`
	Weight        *float64 `json:"weight_kg"`
	Bust          *float64 `json:"bust_cm"`
	Waist         *float64 `json:"waist_cm"`
	Hip           *float64 `json:"hip_cm"`
	Cup           string   `json:"cup"`
	Agency        string   `json:"agency"`
	Debut         string   `json:"debut_date"`
	Activity      string   `json:"activity"`
	Hobbies       string   `json:"hobbies"`
	Skills        string   `json:"skills"`
	Locked        []string `json:"locked_fields"`
}

func (p *ActorInfo) Normalize(now time.Time) error {
	for _, field := range []*string{&p.RomanizedName, &p.Kana, &p.Birthplace, &p.Agency, &p.Hobbies, &p.Skills, &p.Cup, &p.BloodType, &p.Activity} {
		*field = strings.TrimSpace(*field)
		if len([]rune(*field)) > 120 {
			return errors.New("个人资料每项最多 120 字")
		}
	}
	p.BloodType = strings.ToUpper(p.BloodType)
	p.Cup = strings.ToUpper(p.Cup)
	if !slices.Contains([]string{"", "A", "B", "O", "AB"}, p.BloodType) || len([]rune(p.Cup)) > 8 ||
		!slices.Contains([]string{"", "活跃", "休业", "引退"}, p.Activity) {
		return errors.New("请检查血型、罩杯和活跃状态")
	}
	for _, s := range []string{p.Birthday, p.Debut} {
		if s == "" {
			continue
		}
		if _, e := time.Parse(time.DateOnly, s); e != nil || s < "0001-01-01" || s > now.Format(time.DateOnly) {
			return errors.New("请填写有效的出生日期和出道日期，不能晚于今天")
		}
	}
	if p.Debut != "" && p.Debut < p.Birthday {
		return errors.New("出道日期不能早于出生日期")
	}
	for _, v := range []*float64{p.Height, p.Weight, p.Bust, p.Waist, p.Hip} {
		if v != nil && (*v <= 0 || *v > 999.9 || math.Round(*v*10)/10 != *v) {
			return errors.New("身高、体重和三围须为 0.1 至 999.9 的数值，最多一位小数")
		}
	}
	fields := []string{"romanized_name", "kana", "birthday", "birthplace", "blood_type", "height_cm", "weight_kg", "bust_cm", "waist_cm", "hip_cm", "cup", "agency", "debut_date", "activity", "hobbies", "skills", "biography"}
	for _, key := range p.Locked {
		if !slices.Contains(fields, key) {
			return errors.New("未知的锁定字段")
		}
	}
	slices.Sort(p.Locked)
	p.Locked = slices.Compact(p.Locked)
	return nil
}
