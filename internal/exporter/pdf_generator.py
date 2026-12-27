import os
import sys
import json
import arabic_reshaper
from bidi.algorithm import get_display
from reportlab.lib.pagesizes import A4, landscape
from reportlab.lib import colors
from reportlab.platypus import SimpleDocTemplate, Paragraph, Spacer, Table, TableStyle
from reportlab.lib.styles import getSampleStyleSheet, ParagraphStyle
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont

# 1. Register Arabic Fonts
font_path = r'C:\Windows\Fonts\arial.ttf'
bold_font_path = r'C:\Windows\Fonts\arialbd.ttf'

if not os.path.exists(font_path):
    font_path = r'C:\Windows\Fonts\tahoma.ttf'
    bold_font_path = r'C:\Windows\Fonts\tahomabd.ttf'

pdfmetrics.registerFont(TTFont('Arabic', font_path))
if os.path.exists(bold_font_path):
    pdfmetrics.registerFont(TTFont('Arabic-Bold', bold_font_path))
else:
    pdfmetrics.registerFont(TTFont('Arabic-Bold', font_path))

def ar(text):
    if text is None:
        return ''
    s = str(text).strip()
    if not s:
        return ''
    try:
        has_arabic = any('\u0600' <= char <= '\u06FF' or '\u0750' <= char <= '\u077F' or '\u08A0' <= char <= '\u08FF' for char in s)
        if has_arabic:
            reshaped = arabic_reshaper.reshape(s)
            return get_display(reshaped)
        return s
    except Exception:
        return s

def format_cell_value(val, col_name=''):
    if val is None:
        return ''
    s = str(val).strip()
    if not s:
        return ''

    col_lower = (col_name or '').lower()
    is_id_or_phone = any(k in col_lower for k in [
        'هاتف', 'جوال', 'تلفون', 'phone', 'mobile',
        'رقم الحساب', 'رقم العميل', 'رقم السند', 'رقم الفاتورة', 'رقم الفرع',
        'كود', 'code', 'معرف', 'id'
    ])

    cleaned = s.replace(',', '')
    try:
        # Avoid altering dates like "2026-11-07" or times like "14:30:00"
        if '-' in s or '/' in s or ':' in s:
            return s
        
        f = float(cleaned)
        # If integer or float with trailing zeroes (like 150.000000 or 100000.000000)
        if f.is_integer() or abs(f - round(f)) < 0.00001:
            int_val = int(round(f))
            if is_id_or_phone:
                return str(int_val)
            else:
                return f"{int_val:,}"
        else:
            if is_id_or_phone:
                return str(int(round(f)))
            # For numbers with actual cents, round to 2 decimals without trailing zeroes
            rounded = round(f, 2)
            if rounded.is_integer():
                return f"{int(rounded):,}"
            formatted = f"{rounded:,.2f}".rstrip('0').rstrip('.')
            return formatted
    except Exception:
        return s

def generate_pdf(json_path, output_path):
    with open(json_path, 'r', encoding='utf-8') as f:
        req = json.load(f)

    title = req.get('title') or 'كشف حساب تحليلي'
    subtitle = req.get('subtitle') or 'نظام هيرمس لإدارة قواعد البيانات والذكاء الاصطناعي المؤسسي'
    columns = req.get('columns') or []
    rows = req.get('rows') or []
    summary_notes = req.get('summary_notes') or ''

    num_cols = len(columns)
    is_landscape = num_cols > 5
    page_size = landscape(A4) if is_landscape else A4
    page_width, page_height = page_size

    margin = 30
    available_width = page_width - (margin * 2)

    doc = SimpleDocTemplate(
        output_path,
        pagesize=page_size,
        rightMargin=margin,
        leftMargin=margin,
        topMargin=margin,
        bottomMargin=margin
    )
    story = []

    # Styles
    title_style = ParagraphStyle(
        'DocTitle',
        fontName='Arabic-Bold',
        fontSize=18,
        leading=22,
        alignment=1, # Center
        textColor=colors.HexColor('#1d3557')
    )

    sub_style = ParagraphStyle(
        'DocSub',
        fontName='Arabic',
        fontSize=10,
        leading=14,
        alignment=1, # Center
        textColor=colors.HexColor('#64748b')
    )

    story.append(Paragraph(ar(title), title_style))
    story.append(Spacer(1, 4))
    story.append(Paragraph(ar(subtitle), sub_style))
    story.append(Spacer(1, 14))

    if columns:
        # Reverse columns for RTL rendering (so first Arabic column is on the right)
        display_headers = [ar(c) for c in reversed(columns)]

        header_cell_style = ParagraphStyle(
            'HCell',
            fontName='Arabic-Bold',
            fontSize=10,
            leading=12,
            alignment=1, # Center
            textColor=colors.white
        )

        data_cell_style = ParagraphStyle(
            'DCell',
            fontName='Arabic',
            fontSize=9.5,
            leading=12,
            alignment=1, # Center
            textColor=colors.HexColor('#1e293b')
        )

        table_data = []

        # 1. Header row
        header_row = [Paragraph(h, header_cell_style) for h in display_headers]
        table_data.append(header_row)

        # 2. Data rows
        for row in rows:
            # Pair each value with its column name before reversing
            paired = []
            for cIdx in range(num_cols):
                val = row[cIdx] if cIdx < len(row) else ''
                col_name = columns[cIdx] if cIdx < len(columns) else ''
                paired.append((val, col_name))
            
            # Reverse for RTL
            reversed_paired = list(reversed(paired))

            row_cells = []
            for val, col_name in reversed_paired:
                formatted = format_cell_value(val, col_name)
                cell_text = ar(formatted)
                row_cells.append(Paragraph(cell_text, data_cell_style))
            table_data.append(row_cells)

        # 3. Summary row if present
        if summary_notes:
            sum_formatted = format_cell_value(summary_notes, 'summary')
            sum_cell = Paragraph(
                ar(f"ملاحظات وإجماليات: {sum_formatted}"),
                ParagraphStyle('SumCell', fontName='Arabic-Bold', fontSize=9.5, leading=12, alignment=1, textColor=colors.HexColor('#0f172a'))
            )
            summary_row = [sum_cell] + [''] * (num_cols - 1)
            table_data.append(summary_row)

        col_width = available_width / float(num_cols)
        col_widths = [col_width] * num_cols

        table_styles = [
            ('BACKGROUND', (0, 0), (-1, 0), colors.HexColor('#1d3557')),
            ('ALIGN', (0, 0), (-1, -1), 'CENTER'),
            ('VALIGN', (0, 0), (-1, -1), 'MIDDLE'),
            ('BOTTOMPADDING', (0, 0), (-1, 0), 7),
            ('TOPPADDING', (0, 0), (-1, 0), 7),
            ('BOTTOMPADDING', (0, 1), (-1, -1), 5.5),
            ('TOPPADDING', (0, 1), (-1, -1), 5.5),
            ('GRID', (0, 0), (-1, -1), 0.5, colors.HexColor('#cbd5e1')),
            ('ROWBACKGROUNDS', (0, 1), (-1, len(rows)), [colors.white, colors.HexColor('#f8fafc')]),
        ]

        if summary_notes:
            table_styles.append(('SPAN', (0, -1), (-1, -1)))
            table_styles.append(('BACKGROUND', (0, -1), (-1, -1), colors.HexColor('#e2e8f0')))
            table_styles.append(('TOPPADDING', (0, -1), (-1, -1), 6))
            table_styles.append(('BOTTOMPADDING', (0, -1), (-1, -1), 6))

        t = Table(table_data, colWidths=col_widths, repeatRows=1)
        t.setStyle(TableStyle(table_styles))
        story.append(t)

    doc.build(story)

if __name__ == '__main__':
    if len(sys.argv) < 3:
        print("Usage: python pdf_generator.py <json_path> <output_path>")
        sys.exit(1)
    generate_pdf(sys.argv[1], sys.argv[2])
    print("SUCCESS")
